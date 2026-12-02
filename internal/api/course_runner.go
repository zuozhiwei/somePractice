package api

import (
	"database/sql"
	"net/http"
	"os"
	"strings"
	"time"

	"skilltree-go/internal/curriculum"
)

func courseRunnerConfigured() bool {
	return len(os.Getenv("SKILLTREE_GRADER_TOKEN")) >= 32
}

func usesCourseRunner(spec curriculum.Assessment) bool {
	return spec.Number >= 1 && spec.Number <= 33 && (spec.Mode == "browser" || spec.Mode == "script")
}

func runnerAuthorized(w http.ResponseWriter, r *http.Request) bool {
	token := os.Getenv("SKILLTREE_GRADER_TOKEN")
	if !courseRunnerConfigured() {
		reply(w, 503, nil, "后台验收器未配置")
		return false
	}
	provided, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !matchingSecret(token, provided) {
		reply(w, 401, nil, "验收器身份无效")
		return false
	}
	return true
}

type graderClaim struct {
	ID       string            `json:"id"`
	Number   int               `json:"number"`
	Version  string            `json:"ruleVersion"`
	Lease    string            `json:"lease"`
	Artifact string            `json:"artifactName"`
	Digest   string            `json:"digest"`
	Expected map[string]string `json:"expected"`
}

func (a *App) runnerClaim(w http.ResponseWriter, r *http.Request) {
	if !runnerAuthorized(w, r) {
		return
	}
	now := time.Now()
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w)
		return
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(r.Context(), `SELECT v.id FROM course_attempts v JOIN course_tasks t ON t.task_id=v.task_id
		WHERE v.state='QUEUED' AND v.expires>? AND v.submission_id IS NULL AND
			v.artifact_name<>'' AND t.number BETWEEN 1 AND 33 AND json_extract(t.spec,'$.mode') IN ('browser','script') AND
			NOT EXISTS(SELECT 1 FROM course_archive_tasks b WHERE b.task_id=v.task_id)
		ORDER BY v.created,v.rowid LIMIT 1`, now.Unix()).Scan(&id)
	if err == sql.ErrNoRows {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		fail(w)
		return
	}
	v, err := scanAttempt(tx.QueryRowContext(r.Context(), selectAttempt+"WHERE v.id=?", id))
	if err != nil {
		fail(w)
		return
	}
	lease := randomAttemptID()
	_, err = tx.ExecContext(r.Context(), `UPDATE course_attempts
		SET state='RUNNING',lease=?,expires=? WHERE id=?`, lease, now.Add(5*time.Minute).Unix(), id)
	if err != nil {
		fail(w)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w)
		return
	}
	ok(w, graderClaim{id, v.Spec.Number, v.Spec.Version, lease, v.ArtifactName, v.Digest, v.Delivery.Expected})
}

func (a *App) runnerArtifact(w http.ResponseWriter, r *http.Request) {
	if !runnerAuthorized(w, r) {
		return
	}
	id := r.PathValue("attempt")
	var name string
	err := a.DB.QueryRowContext(r.Context(), `SELECT artifact_name FROM course_attempts
		WHERE id=? AND lease=? AND state='RUNNING' AND expires>? AND submission_id IS NULL`,
		id, r.Header.Get("X-Assessment-Lease"), time.Now().Unix()).Scan(&name)
	if err == sql.ErrNoRows {
		reply(w, 404, nil, "验收版本已结束或不存在")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	serveCourseArtifact(w, r, id, name)
}

func (a *App) runnerReport(w http.ResponseWriter, r *http.Request) {
	if !runnerAuthorized(w, r) {
		return
	}
	var input struct {
		Digest      string       `json:"digest"`
		Version     string       `json:"ruleVersion"`
		Nodes       []nodeResult `json:"nodes"`
		Regression  string       `json:"regression"`
		Environment string       `json:"environment"`
	}
	if err := readJSON(w, r, &input, 24<<10); err != nil {
		bad(w, "验收结果格式无效")
		return
	}
	id := r.PathValue("attempt")
	lease := r.Header.Get("X-Assessment-Lease")
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w)
		return
	}
	defer tx.Rollback()
	v, err := scanAttempt(tx.QueryRowContext(r.Context(), selectAttempt+`WHERE v.id=? AND v.lease=?
		AND v.state='RUNNING' AND v.expires>? AND v.submission_id IS NULL`, id, lease, time.Now().Unix()))
	if err == sql.ErrNoRows {
		reply(w, 409, nil, "验收版本已结束")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	if !usesCourseRunner(v.Spec) || v.ArtifactName == "" {
		reply(w, 409, nil, "本任务不适用自动验收")
		return
	}
	if !digestPattern.MatchString(v.Digest) || v.Digest != input.Digest || v.Spec.Version != input.Version {
		bad(w, "作品摘要或规则版本不匹配")
		return
	}
	rep, err := buildReport(v.Spec, "script", input.Nodes, input.Regression, input.Environment)
	if err != nil {
		bad(w, err.Error())
		return
	}
	approved, archived, err := courseSubmissionUnavailable(r.Context(), tx, v)
	if err != nil {
		fail(w)
		return
	}
	if archived {
		reply(w, 409, nil, "本任务已归档")
		return
	}
	v.Report = &rep
	v.State = "READY"
	if !approved && rep.Score != nil && *rep.Score == 10 {
		err = a.recordCourseSubmission(r.Context(), tx, &v, "APPROVED")
	} else {
		err = updateCourseAttemptResult(r.Context(), tx, &v)
		v.CanSubmitForReview = !approved && v.canRequestReview()
	}
	if err != nil {
		fail(w)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w)
		return
	}
	ok(w, v)
}
