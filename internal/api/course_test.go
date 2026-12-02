package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"skilltree-go/internal/curriculum"
)

func testResponse[T any](t *testing.T, w *httptest.ResponseRecorder, code int) T {
	t.Helper()
	if w.Code != code {
		t.Fatalf("HTTP %d expected %d: %s", w.Code, code, w.Body)
	}
	var payload struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Data
}

func testCourseDelivery(t *testing.T, h http.Handler, id int64, token string, d courseDelivery, name string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	var raw bytes.Buffer
	mw := multipart.NewWriter(&raw)
	meta, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if err = mw.WriteField("delivery", string(meta)); err != nil {
		t.Fatal(err)
	}
	if name != "" {
		part, err := mw.CreateFormFile("artifact", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(file); err != nil {
			t.Fatal(err)
		}
	}
	if err = mw.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", fmt.Sprintf("/api/course/tasks/%d/attempts", id), &raw)
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func testArchiveFile(t *testing.T, path, content string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	f, err := z.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestFoundationUpgradeAndReviewUsesExactSubmittedVersion(t *testing.T) {
	db, h := testApp(t)
	t.Setenv("SKILLTREE_WORK_DIR", t.TempDir())
	t.Setenv("SKILLTREE_GRADER_TOKEN", "")
	if _, err := db.Exec(`INSERT INTO user_task_submissions(user_id,task_id,status,submission_data,ai_review_count) VALUES(1,1,'APPROVED','previous submission',0);
		INSERT INTO user_level_progress(level_id,user_id,status,progress,xp_earned) VALUES(1,1,'COMPLETED',100,10);
		UPDATE users SET total_xp=15 WHERE id=1;
		INSERT INTO users(id,username,password,role,level,total_xp) SELECT 2,'teacher',password,'TEACHER',0,0 FROM users WHERE id=1;
		INSERT INTO users(id,username,password,role,level,total_xp) SELECT 3,'another',password,'INTERNAL',70,0 FROM users WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	p, err := curriculum.LoadFoundation()
	if err != nil {
		t.Fatal(err)
	}
	if result, err := p.Publish(db, false, false); err != nil || result != "rehearsal passed" {
		t.Fatal(result, err)
	}
	if _, err = p.Publish(db, false, true); err != nil {
		t.Fatal(err)
	}
	if result, err := p.Publish(db, false, true); err != nil || result != "already published" {
		t.Fatal(result, err)
	}
	var number, level int64
	if err = db.QueryRow("SELECT c.task_id,t.level_id FROM course_tasks c JOIN tasks t ON t.id=c.task_id WHERE c.number=1").Scan(&number, &level); err != nil {
		t.Fatal(err)
	}
	if number == 1 || level == 1 {
		t.Fatal("new task reuses legacy IDs")
	}
	student := loginToken(t, h)
	authenticate := func(username string) string {
		type response struct {
			Token string `json:"token"`
		}
		return testResponse[response](t, call(h, "POST", "/api/auth/login", `{"username":"`+username+`","password":"correct-password"}`, ""), 200).Token
	}
	teacher, other := authenticate("teacher"), authenticate("another")
	progress := testResponse[map[string]any](t, call(h, "GET", "/api/maps/progress", "", student), 200)
	if progress["totalLevels"] != float64(40) || progress["totalMaps"] != float64(5) || progress["totalXp"] != float64(15) || progress["completedLevels"] != float64(0) {
		t.Fatal(progress)
	}
	old := testResponse[map[string]any](t, call(h, "GET", "/api/levels/1", "", student), 200)
	if old["archived"] != true {
		t.Fatal(old)
	}
	if w := call(h, "POST", "/api/tasks/1/submit", `{"submissionData":"attempt"}`, student); w.Code != 409 {
		t.Fatal(w.Body)
	}
	var oldText string
	if err = db.QueryRow("SELECT submission_data FROM user_task_submissions WHERE task_id=1").Scan(&oldText); err != nil || oldText != "previous submission" {
		t.Fatal(oldText, err)
	}

	work := []byte("<!doctype html><html><body><h1>我是小林</h1><p>介绍文字</p></body></html>")
	delivery := courseDelivery{Version: "T01-v1", Starter: "从空目录开始", Expected: map[string]string{"heading": "我是小林", "intro": "介绍文字"},
		Digest: strings.Repeat("0", 64), BrowserNodes: []nodeResult{{passed, "网页打开"}, {failed, "标题不同"}, {environmentBlocked, "环境稍后再试"}}}
	bad := testCourseDelivery(t, h, number, student, delivery, "index.html", work)
	if bad.Code != 400 {
		t.Fatal(bad.Body)
	}
	delivery.Digest = fmt.Sprintf("%x", sha256.Sum256(work))
	v := testResponse[attempt](t, testCourseDelivery(t, h, number, student, delivery, "index.html", work), 200)
	if v.Report == nil || v.Report.Confirmed != 4 || v.Report.Pending != 3 || v.Report.Score != nil || v.State != "READY" || !v.CanSubmitForReview || v.SubmissionID != nil {
		t.Fatalf("wrong partial report %+v", v.Report)
	}
	prefix := "/api/course/attempts/" + v.ID
	if w := call(h, "GET", prefix+"/artifact", "", other); w.Code != 404 {
		t.Fatal(w.Body)
	}
	if w := call(h, "GET", prefix+"/artifact", "", teacher); w.Code != 404 {
		t.Fatal("unsubmitted artefacts are private")
	}
	v = testResponse[attempt](t, call(h, "POST", prefix+"/submit", `{"submitForManual":false}`, student), 200)
	if v.SubmissionID == nil {
		t.Fatal("no final submission")
	}
	again := testResponse[attempt](t, call(h, "POST", prefix+"/submit", `{}`, student), 200)
	if *v.SubmissionID != *again.SubmissionID {
		t.Fatal("retry created a duplicate")
	}
	sub := fmt.Sprintf("/api/submissions/%d", *v.SubmissionID)
	if w := call(h, "POST", sub+"/ai-review", `{}`, student); w.Code != 400 {
		t.Fatal(w.Body)
	}
	if w := call(h, "PUT", sub+"/review", `{"status":"APPROVED","reviewComment":"peer"}`, other); w.Code != 403 {
		t.Fatal(w.Body)
	}
	if w := call(h, "PUT", sub+"/review", `{"status":"APPROVED"}`, teacher); w.Code != 400 {
		t.Fatal(w.Body)
	}
	if w := call(h, "GET", prefix+"/artifact", "", teacher); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), work) || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("teacher cannot verify the exact source package")
	}
	testResponse[map[string]any](t, call(h, "GET", sub+"/assessment", "", teacher), 200)
	testResponse[map[string]any](t, call(h, "PUT", sub+"/review", `{"status":"APPROVED","reviewComment":"现场确认标题并检查源码"}`, teacher), 200)
	var status string
	var xp int
	if err = db.QueryRow("SELECT status FROM user_level_progress WHERE user_id=1 AND level_id=?", level).Scan(&status); err != nil || status != "COMPLETED" {
		t.Fatal(status, err)
	}
	if err = db.QueryRow("SELECT total_xp FROM users WHERE id=1").Scan(&xp); err != nil || xp != 35 {
		t.Fatal(xp, err)
	}
}

func TestCourseRunnerRequiresItsLeaseAndAwardsXPOnce(t *testing.T) {
	db, h := testApp(t)
	key := strings.Repeat("judge-secret-", 6)
	t.Setenv("SKILLTREE_WORK_DIR", t.TempDir())
	t.Setenv("SKILLTREE_GRADER_TOKEN", key)
	p, err := curriculum.LoadFoundation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Publish(db, false, true); err != nil {
		t.Fatal(err)
	}
	var taskID int64
	if err = db.QueryRow("SELECT task_id FROM course_tasks WHERE number=6").Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, h)
	delivery := courseDelivery{Version: "T06-v1", Starter: "从空目录开始"}
	bad := testCourseDelivery(t, h, taskID, token, delivery, "task.zip", testArchiveFile(t, "../index.html", "illegal path"))
	if bad.Code != 400 {
		t.Fatal(bad.Body)
	}
	source := testArchiveFile(t, "frontend/index.html", "<h1>fixture</h1>")
	v := testResponse[attempt](t, testCourseDelivery(t, h, taskID, token, delivery, "task.zip", source), 200)
	if v.State != "QUEUED" || v.Report != nil {
		t.Fatal(v)
	}
	delivery.Version = "T06-v2"
	second := testResponse[attempt](t, testCourseDelivery(t, h, taskID, token, delivery, "task.zip", source), 200)
	if _, err := db.Exec(`UPDATE course_attempts SET created=(SELECT created FROM course_attempts WHERE id=?) WHERE id=?`, v.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	noClaim := call(h, "POST", "/api/runner/claim", `{}`, token)
	if noClaim.Code != 401 {
		t.Fatal(noClaim.Body)
	}
	claim := testResponse[graderClaim](t, call(h, "POST", "/api/runner/claim", `{}`, key), 200)
	if claim.ID != v.ID || claim.Number != 6 || claim.Digest != v.Digest {
		t.Fatal(claim)
	}
	nextClaim := testResponse[graderClaim](t, call(h, "POST", "/api/runner/claim", `{}`, key), 200)
	if nextClaim.ID != second.ID || nextClaim.Lease == claim.Lease {
		t.Fatal(nextClaim)
	}
	path := "/api/runner/attempts/" + v.ID
	runnerCall := func(method, path, body, lease string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("X-Assessment-Lease", lease)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	if w := runnerCall("GET", path+"/artifact", "", "incorrect"); w.Code != 404 {
		t.Fatal(w.Body)
	}
	if w := runnerCall("GET", path+"/artifact", "", claim.Lease); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), source) {
		t.Fatal("runner source incorrect")
	}
	result := fmt.Sprintf(`{"ruleVersion":%q,"digest":%q,"nodes":[{"status":"PASSED"},{"status":"PASSED"},{"status":"PASSED"}]}`, claim.Version, claim.Digest)
	if w := runnerCall("POST", path+"/report", result, "wrong"); w.Code != 409 {
		t.Fatal(w.Body)
	}
	if w := runnerCall("POST", path+"/report", strings.Replace(result, claim.Digest, strings.Repeat("0", 64), 1), claim.Lease); w.Code != 400 {
		t.Fatal(w.Body)
	}
	graded := testResponse[attempt](t, runnerCall("POST", path+"/report", result, claim.Lease), 200)
	if graded.ReviewStatus != "APPROVED" || graded.SubmissionID == nil || graded.CanSubmitForReview {
		t.Fatal(graded)
	}
	if w := runnerCall("POST", path+"/report", result, claim.Lease); w.Code != 409 {
		t.Fatal(w.Body)
	}
	testResponse[attempt](t, runnerCall("POST", "/api/runner/attempts/"+second.ID+"/report", result, nextClaim.Lease), 200)
	view := testResponse[attempt](t, call(h, "GET", "/api/course/attempts/"+v.ID, "", token), 200)
	if view.Report.Score == nil || *view.Report.Score != 10 || view.Report.Source != "script" || view.SubmissionID == nil || view.ReviewStatus != "APPROVED" {
		t.Fatal(view)
	}
	history := testResponse[[]attempt](t, call(h, "GET", fmt.Sprintf("/api/course/tasks/%d/attempts", taskID), "", token), 200)
	if len(history) != 2 || history[1].ID != v.ID || history[1].ReviewStatus != "APPROVED" {
		t.Fatal(history)
	}
	var xp, reward, approvals int
	if err = db.QueryRow(`SELECT (SELECT total_xp FROM users WHERE id=1), xp_reward,
		(SELECT count(*) FROM user_task_submissions WHERE user_id=1 AND task_id=tasks.id AND status='APPROVED')
		FROM tasks WHERE id=?`, taskID).Scan(&xp, &reward, &approvals); err != nil || xp != reward || reward <= 0 || approvals != 1 {
		t.Fatal(xp, err)
	}
	var progress string
	if err = db.QueryRow(`SELECT status FROM user_level_progress WHERE user_id=1 AND level_id=(SELECT level_id FROM tasks WHERE id=?)`, taskID).Scan(&progress); err != nil || progress != "COMPLETED" {
		t.Fatal(progress, err)
	}
}

func TestBrowserChecksAreHintsAndManualReviewRequiresAnEnvironmentalBlock(t *testing.T) {
	db, h := testApp(t)
	key := strings.Repeat("judge-secret-", 6)
	t.Setenv("SKILLTREE_WORK_DIR", t.TempDir())
	t.Setenv("SKILLTREE_GRADER_TOKEN", key)
	p, err := curriculum.LoadFoundation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Publish(db, false, true); err != nil {
		t.Fatal(err)
	}
	var taskID int64
	if err = db.QueryRow("SELECT task_id FROM course_tasks WHERE number=1").Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, h)
	work := []byte("<!doctype html><h1>我是小林</h1><p>介绍文字</p>")
	delivery := courseDelivery{Version: "T01-v1", Starter: "从空目录开始", Expected: map[string]string{"heading": "我是小林", "intro": "介绍文字"},
		Digest: fmt.Sprintf("%x", sha256.Sum256(work)), BrowserNodes: []nodeResult{{Status: passed}, {Status: passed}, {Status: passed}}}
	v := testResponse[attempt](t, testCourseDelivery(t, h, taskID, token, delivery, "index.html", work), 200)
	if v.State != "QUEUED" || v.Report != nil || v.SubmissionID != nil || v.CanSubmitForReview {
		t.Fatal(v)
	}
	path := "/api/course/attempts/" + v.ID
	if w := call(h, "POST", path+"/submit", `{"submitForManual":true}`, token); w.Code != 409 {
		t.Fatal(w.Body)
	}
	report := func(state string) attempt {
		t.Helper()
		claim := testResponse[graderClaim](t, call(h, "POST", "/api/runner/claim", `{}`, key), 200)
		if claim.ID != v.ID || claim.Number != 1 {
			t.Fatal(claim)
		}
		body := fmt.Sprintf(`{"ruleVersion":%q,"digest":%q,"nodes":[{"status":"PASSED"},{"status":%q},{"status":"PASSED"}]}`, claim.Version, claim.Digest, state)
		req := httptest.NewRequest("POST", "/api/runner/attempts/"+v.ID+"/report", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("X-Assessment-Lease", claim.Lease)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return testResponse[attempt](t, res, 200)
	}
	if graded := report(failed); graded.State != "READY" || graded.SubmissionID != nil || graded.CanSubmitForReview {
		t.Fatal(graded)
	}
	if w := call(h, "POST", path+"/submit", `{"submitForManual":true}`, token); w.Code != 409 {
		t.Fatal(w.Body)
	}
	for version := 2; version <= 9; version++ {
		delivery.Version = fmt.Sprintf("T01-v%d", version)
		v = testResponse[attempt](t, testCourseDelivery(t, h, taskID, token, delivery, "index.html", work), 200)
		if v.State != "QUEUED" {
			t.Fatal(v)
		}
		if graded := report(failed); graded.CanSubmitForReview {
			t.Fatal(graded)
		}
	}
	path = "/api/course/attempts/" + v.ID
	testResponse[attempt](t, call(h, "POST", path+"/retry", "", token), 200)
	if graded := report(environmentBlocked); graded.State != "READY" || graded.SubmissionID != nil || !graded.CanSubmitForReview {
		t.Fatal(graded)
	}
	sub := testResponse[attempt](t, call(h, "POST", path+"/submit", `{"submitForManual":true}`, token), 200)
	if sub.ReviewStatus != "PENDING" || sub.SubmissionID == nil || sub.CanSubmitForReview {
		t.Fatal(sub)
	}
	var deploymentTaskID int64
	if err = db.QueryRow("SELECT task_id FROM course_tasks WHERE number=34").Scan(&deploymentTaskID); err != nil {
		t.Fatal(err)
	}
	manual := courseDelivery{Version: "T34-v1", Starter: "T33"}
	manualAttempt := testResponse[attempt](t, testCourseDelivery(t, h, deploymentTaskID, token, manual, "release.zip", testArchiveFile(t, "README.md", "发布说明")), 200)
	if manualAttempt.State != "READY" || manualAttempt.Report.Source != "manual" || !manualAttempt.CanSubmitForReview {
		t.Fatal(manualAttempt)
	}
	if w := call(h, "POST", "/api/runner/claim", `{}`, key); w.Code != 204 {
		t.Fatal(w.Body)
	}
	var xp int
	if err = db.QueryRow("SELECT total_xp FROM users WHERE id=1").Scan(&xp); err != nil || xp != 0 {
		t.Fatal(xp, err)
	}

	repository := courseDelivery{Starter: delivery.Starter, RepoURL: "https://example.com/course", Commit: strings.Repeat("a", 40)}
	for version := 10; version <= 13; version++ {
		repository.Version = fmt.Sprintf("T01-v%d", version)
		if draft := testResponse[attempt](t, testCourseDelivery(t, h, taskID, token, repository, "", nil), 200); !draft.CanSubmitForReview {
			t.Fatal(draft)
		}
	}
	t.Setenv("SKILLTREE_GRADER_TOKEN", "")
	for version := 14; version <= 17; version++ {
		delivery.Version = fmt.Sprintf("T01-v%d", version)
		if draft := testResponse[attempt](t, testCourseDelivery(t, h, taskID, token, delivery, "index.html", work), 200); !draft.CanSubmitForReview {
			t.Fatal(draft)
		}
	}
	delivery.Version, repository.Version = "T01-v18", "T01-v18"
	if w := testCourseDelivery(t, h, taskID, token, repository, "", nil); w.Code != 409 {
		t.Fatal(w.Body)
	}
	if w := testCourseDelivery(t, h, taskID, token, delivery, "index.html", work); w.Code != 409 {
		t.Fatal(w.Body)
	}
}
