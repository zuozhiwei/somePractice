package api

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"skilltree-go/internal/curriculum"
)

type attempt struct {
	ID           string                `json:"id"`
	TaskID       int64                 `json:"taskId"`
	SubmissionID *int64                `json:"submissionId,omitempty"`
	ArtifactName string                `json:"artifactName,omitempty"`
	Digest       string                `json:"digest,omitempty"`
	Bytes        int64                 `json:"bytes"`
	Delivery     courseDelivery        `json:"delivery"`
	State        string                `json:"state"`
	Report       *assessmentReport     `json:"report,omitempty"`
	Created      int64                 `json:"created"`
	Spec         curriculum.Assessment `json:"assessment"`
	expires      int64
	owner        int64
}

const selectAttempt = `SELECT v.id,v.user_id,v.task_id,v.submission_id,v.artifact_name,v.artifact_hash,v.bytes,
	v.delivery,v.state,v.report,v.created,v.expires,t.spec
	FROM course_attempts v JOIN course_tasks t ON t.task_id=v.task_id `

func scanAttempt(row interface{ Scan(...any) error }) (attempt, error) {
	var v attempt
	var delivery, spec string
	var report sql.NullString
	err := row.Scan(&v.ID, &v.owner, &v.TaskID, &v.SubmissionID, &v.ArtifactName, &v.Digest, &v.Bytes, &delivery, &v.State, &report, &v.Created, &v.expires, &spec)
	if err != nil {
		return v, err
	}
	if err = json.Unmarshal([]byte(delivery), &v.Delivery); err != nil {
		return v, err
	}
	if err = json.Unmarshal([]byte(spec), &v.Spec); err != nil {
		return v, err
	}
	if report.Valid {
		err = json.Unmarshal([]byte(report.String), &v.Report)
	}
	// An abandoned run can still be submitted or retried with the same source.
	if v.State != "READY" && v.expires <= time.Now().Unix() {
		rep := pendingReport(v.Spec, "script", environmentBlocked, "验收器暂未完成本次运行。可以重试或提交教师。")
		v.State, v.Report = "READY", &rep
	}
	return v, err
}

func loadAssessment(db *sql.DB, r *http.Request, taskID int64) (curriculum.Assessment, error) {
	var spec curriculum.Assessment
	var raw string
	err := db.QueryRowContext(r.Context(), "SELECT spec FROM course_tasks WHERE task_id=?", taskID).Scan(&raw)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &spec)
	}
	return spec, err
}

func serveAttempt(w http.ResponseWriter, v attempt, err error) {
	if err == sql.ErrNoRows {
		reply(w, 404, nil, "验收记录不存在")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	ok(w, v)
}

func (a *App) courseAttempts(w http.ResponseWriter, r *http.Request, user int64) {
	taskID, err := idParam(r)
	if err != nil {
		bad(w, "任务编号无效")
		return
	}
	rows, err := a.DB.QueryContext(r.Context(), selectAttempt+"WHERE v.user_id=? AND v.task_id=? AND v.submission_id IS NULL ORDER BY v.created DESC,v.id DESC LIMIT 8", user, taskID)
	if err != nil {
		fail(w)
		return
	}
	defer rows.Close()
	out := []attempt{}
	for rows.Next() {
		v, err := scanAttempt(rows)
		if err != nil {
			fail(w)
			return
		}
		out = append(out, v)
	}
	if rows.Err() != nil {
		fail(w)
		return
	}
	ok(w, out)
}

func (a *App) createCourseAttempt(w http.ResponseWriter, r *http.Request, user int64) {
	taskID, err := idParam(r)
	if err != nil {
		bad(w, "任务编号无效")
		return
	}
	spec, err := loadAssessment(a.DB, r, taskID)
	if err == sql.ErrNoRows {
		reply(w, 404, nil, "课程任务不存在")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	if !a.allowAttempt("course-upload:"+strconv.FormatInt(user, 10), 30) {
		reply(w, 429, nil, "上传频率过高，请稍后再试")
		return
	}
	delivery, artifact, err := receiveDelivery(w, r, spec)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if artifact != nil {
		defer os.Remove(artifact.temp)
	}
	state, report, err := initialAssessment(spec, delivery, artifact)
	if err != nil {
		bad(w, err.Error())
		return
	}
	delivery.BrowserNodes = nil
	delivery.Digest = ""
	rawDelivery, err := json.Marshal(delivery)
	if err != nil {
		fail(w)
		return
	}
	id := randomAttemptID()
	var name, digest string
	var size int64
	if artifact != nil {
		name, digest, size = artifact.name, artifact.hash, artifact.size
	}
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w)
		return
	}
	defer tx.Rollback()
	var drafts, queued int
	var quota, used int64
	var approved, archived bool
	err = tx.QueryRowContext(r.Context(), `SELECT
		(SELECT count(*) FROM course_attempts WHERE user_id=? AND task_id=? AND submission_id IS NULL),
		(SELECT count(*) FROM course_attempts WHERE user_id=? AND state IN ('QUEUED','RUNNING') AND expires>?),
		(SELECT COALESCE(sum(bytes),0) FROM course_attempts WHERE user_id=?),
		(SELECT COALESCE(sum(bytes),0) FROM course_attempts),
		EXISTS(SELECT 1 FROM user_task_submissions WHERE user_id=? AND task_id=? AND status='APPROVED'),
		EXISTS(SELECT 1 FROM course_archive_tasks WHERE task_id=?)`, user, taskID, user, time.Now().Unix(), user, user, taskID, taskID).
		Scan(&drafts, &queued, &quota, &used, &approved, &archived)
	if err != nil {
		fail(w)
		return
	}
	if approved || archived {
		reply(w, 409, nil, "本任务已通过或已归档")
		return
	}
	if drafts >= 8 {
		reply(w, 409, nil, "这里已有 8 个待提交版本。请先删除草稿或选择一个版本提交。")
		return
	}
	if state == "QUEUED" && queued >= 4 {
		reply(w, 429, nil, "已有 4 个版本在验收，请等它们完成后再上传。")
		return
	}
	if quota+size > maxDraftBytes || used+size > maxPlatformBytes {
		reply(w, 413, nil, "作品存储空间不足。可删除未提交的草稿，或改交固定仓库版本。")
		return
	}
	now := time.Now()
	var reportValue any
	if report != nil {
		raw, err := json.Marshal(report)
		if err != nil {
			fail(w)
			return
		}
		reportValue = string(raw)
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO course_attempts
		(id,user_id,task_id,artifact_name,artifact_hash,bytes,delivery,state,report,created,expires)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, id, user, taskID, name, digest, size, string(rawDelivery), state, reportValue, now.Unix(), now.Add(15*time.Minute).Unix())
	if err != nil {
		fail(w)
		return
	}
	if artifact != nil {
		if err = os.Rename(artifact.temp, courseArtifactPath(id)); err != nil {
			fail(w)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		if artifact != nil {
			_ = os.Remove(courseArtifactPath(id))
		}
		fail(w)
		return
	}
	ok(w, attempt{ID: id, TaskID: taskID, ArtifactName: name, Digest: digest, Bytes: size, Delivery: delivery, State: state, Report: report, Created: now.Unix(), Spec: spec})
}

func randomAttemptID() string {
	var bytes [16]byte
	rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}

func initialAssessment(spec curriculum.Assessment, d courseDelivery, file *incomingArtifact) (string, *assessmentReport, error) {
	switch {
	case spec.Mode == "manual" || file == nil:
		rep := pendingReport(spec, "manual", notRun, "由教师检查当前交付版本。")
		return "READY", &rep, nil
	case spec.Mode == "browser":
		if len(d.BrowserNodes) == 0 {
			rep := pendingReport(spec, "browser", notRun, "本次浏览器自测未执行。")
			return "READY", &rep, nil
		}
		if !digestPattern.MatchString(d.Digest) || file.hash != d.Digest {
			return "", nil, fmt.Errorf("文件与浏览器自测版本不同，请重新自测")
		}
		rep, err := buildReport(spec, "browser", d.BrowserNodes, "", "学员浏览器")
		return "READY", &rep, err
	case spec.Mode == "script":
		if len(os.Getenv("SKILLTREE_GRADER_TOKEN")) >= 32 {
			return "QUEUED", nil, nil
		}
		rep := pendingReport(spec, "script", environmentBlocked, "本课程后台验收器未连接。可以提交教师继续验收。")
		return "READY", &rep, nil
	default:
		return "", nil, fmt.Errorf("任务验收方式不可用")
	}
}

func (a *App) ownCourseAttempt(w http.ResponseWriter, r *http.Request, user int64) {
	id := r.PathValue("attempt")
	v, err := scanAttempt(a.DB.QueryRowContext(r.Context(), selectAttempt+"WHERE v.id=? AND v.user_id=?", id, user))
	serveAttempt(w, v, err)
}

func (a *App) deleteCourseAttempt(w http.ResponseWriter, r *http.Request, user int64) {
	id := r.PathValue("attempt")
	if !attemptIDPattern.MatchString(id) {
		reply(w, 404, nil, "验收记录不存在")
		return
	}
	var name string
	err := a.DB.QueryRowContext(r.Context(), `DELETE FROM course_attempts
		WHERE id=? AND user_id=? AND submission_id IS NULL AND (state<>'RUNNING' OR expires<=?)
		RETURNING artifact_name`, id, user, time.Now().Unix()).Scan(&name)
	if err == sql.ErrNoRows {
		reply(w, 409, nil, "该版本正在验收、已提交或不存在")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	if name != "" {
		removeCourseArtifact(id)
	}
	ok(w, nil)
}

func removeCourseArtifact(id string) {
	if attemptIDPattern.MatchString(id) {
		if err := os.Remove(courseArtifactPath(id)); err != nil && !os.IsNotExist(err) {
			log.Printf("course artifact cleanup %s: %v", id, err)
		}
	}
}

func (a *App) retryCourseAttempt(w http.ResponseWriter, r *http.Request, user int64) {
	if len(os.Getenv("SKILLTREE_GRADER_TOKEN")) < 32 {
		reply(w, 503, nil, "后台验收器未连接，可以提交教师")
		return
	}
	id := r.PathValue("attempt")
	now := time.Now()
	result, err := a.DB.ExecContext(r.Context(), `UPDATE course_attempts
		SET state='QUEUED',report=NULL,expires=?,lease=NULL
		WHERE id=? AND user_id=? AND submission_id IS NULL AND artifact_name<>''
			AND (state='READY' OR expires<=?)
			AND task_id IN (SELECT task_id FROM course_tasks WHERE json_extract(spec,'$.mode')='script')
			AND NOT EXISTS(SELECT 1 FROM course_archive_tasks old WHERE old.task_id=course_attempts.task_id)
			AND (SELECT count(*) FROM course_attempts q WHERE user_id=? AND state IN ('RUNNING','QUEUED') AND expires>?)<4`,
		now.Add(15*time.Minute).Unix(), id, user, now.Unix(), user, now.Unix())
	if err != nil {
		fail(w)
		return
	}
	if n, _ := result.RowsAffected(); n != 1 {
		reply(w, 409, nil, "当前版本无法重新验收")
		return
	}
	a.ownCourseAttempt(w, r, user)
}

func (a *App) submitCourseAttempt(w http.ResponseWriter, r *http.Request, user int64) {
	id := r.PathValue("attempt")
	var input struct {
		SubmitForManual bool `json:"submitForManual"`
	}
	if readJSON(w, r, &input, 1024) != nil {
		bad(w, "请求无效")
		return
	}
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w)
		return
	}
	defer tx.Rollback()
	v, err := scanAttempt(tx.QueryRowContext(r.Context(), selectAttempt+"WHERE v.id=? AND v.user_id=?", id, user))
	if err != nil || v.SubmissionID != nil {
		serveAttempt(w, v, err)
		return
	}
	if v.State != "READY" && !input.SubmitForManual {
		reply(w, 409, nil, "验收正在进行，可等待结果或提交教师核验")
		return
	}
	var approved, archived bool
	var levelID int64
	err = tx.QueryRowContext(r.Context(), `SELECT level_id,
		EXISTS(SELECT 1 FROM user_task_submissions WHERE user_id=? AND task_id=t.id AND status='APPROVED'),
		EXISTS(SELECT 1 FROM course_archive_tasks WHERE task_id=t.id) FROM tasks t WHERE id=?`, user, v.TaskID).Scan(&levelID, &approved, &archived)
	if err != nil {
		fail(w)
		return
	}
	if approved || archived {
		reply(w, 409, nil, "本任务已通过或已归档")
		return
	}
	stamp := time.Now().In(a.zone).Format("2006-01-02 15:04:05.999999999")
	_, err = tx.ExecContext(r.Context(), `INSERT INTO user_level_progress(level_id,user_id,status,progress,xp_earned,started_at)
		VALUES(?,?,'LEARNING',1,0,?) ON CONFLICT(level_id,user_id)
		DO UPDATE SET status=CASE WHEN status='LOCKED' THEN 'LEARNING' ELSE status END,started_at=COALESCE(started_at,excluded.started_at)`, levelID, user, stamp)
	if err != nil {
		fail(w)
		return
	}
	text := fmt.Sprintf("T%02d · %s\n起始版本 %s", v.Spec.Number, v.Delivery.Version, v.Delivery.Starter)
	if v.ArtifactName != "" {
		text += "\n源码包 " + v.ArtifactName + "\nSHA-256 " + v.Digest
	}
	if v.Delivery.Commit != "" {
		text += "\n仓库 " + v.Delivery.RepoURL + "\n提交 " + v.Delivery.Commit
	}
	var newID int64
	err = tx.QueryRowContext(r.Context(), `INSERT INTO user_task_submissions(user_id,task_id,submission_data,status,submitted_at,ai_review_count)
		VALUES(?,?,?,'PENDING',?,0) RETURNING id`, user, v.TaskID, text, stamp).Scan(&newID)
	if err != nil {
		fail(w)
		return
	}
	if v.Report == nil {
		rep := pendingReport(v.Spec, "manual", notRun, "已提交教师核验。后台验收未完成。")
		v.Report = &rep
	}
	report, err := json.Marshal(v.Report)
	if err != nil {
		fail(w)
		return
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE course_attempts SET submission_id=?,report=?,state='READY',lease=NULL WHERE id=?`, newID, string(report), id)
	if err != nil {
		fail(w)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w)
		return
	}
	v.SubmissionID, v.State = &newID, "READY"
	ok(w, v)
}

func (a *App) submissionAssessment(w http.ResponseWriter, r *http.Request, user int64) {
	id, err := idParam(r)
	if err != nil {
		bad(w, "提交编号无效")
		return
	}
	v, err := scanAttempt(a.DB.QueryRowContext(r.Context(), selectAttempt+`WHERE v.submission_id=? AND
		(v.user_id=? OR EXISTS(SELECT 1 FROM users reviewer WHERE reviewer.id=? AND reviewer.role IN ('TEACHER','SUPERADMIN')))`, id, user, user))
	if err == sql.ErrNoRows {
		reply(w, 404, nil, "没有此提交的课程验收记录")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	var guide string
	if err = a.DB.QueryRowContext(r.Context(), `SELECT reviewer_guide FROM course_tasks t JOIN users u ON u.id=?
		WHERE t.task_id=? AND u.role IN ('TEACHER','SUPERADMIN')`, user, v.TaskID).Scan(&guide); err != nil && err != sql.ErrNoRows {
		fail(w)
		return
	}
	ok(w, map[string]any{"attempt": v, "reviewerGuide": guide})
}

func (a *App) userCourseArtifact(w http.ResponseWriter, r *http.Request, user int64) {
	id := r.PathValue("attempt")
	var name string
	err := a.DB.QueryRowContext(r.Context(), `SELECT artifact_name FROM course_attempts v WHERE id=? AND
		(v.user_id=? OR (v.submission_id IS NOT NULL AND EXISTS(SELECT 1 FROM users WHERE id=? AND role IN ('TEACHER','SUPERADMIN'))))`, id, user, user).Scan(&name)
	if err == sql.ErrNoRows {
		reply(w, 404, nil, "作品不存在")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	serveCourseArtifact(w, r, id, name)
}
