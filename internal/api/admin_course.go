package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const currentCourseTasks = `
	FROM course_tasks c JOIN tasks t ON t.id=c.task_id
	JOIN levels l ON l.id=t.level_id JOIN maps m ON m.id=l.map_id
	LEFT JOIN course_task_content content ON content.task_id=t.id
	WHERE NOT EXISTS(SELECT 1 FROM course_archive_tasks old WHERE old.task_id=t.id)`

type courseAdminTaskSummary struct {
	ID     int64  `json:"id"`
	Unit   string `json:"unit"`
	Title  string `json:"title"`
	Number int    `json:"number"`
}

type courseAdminTaskInput struct {
	Title                  string `json:"title"`
	Tutorial               string `json:"tutorial"`
	SubmissionRequirements string `json:"submissionRequirements"`
	VideoURL               string `json:"videoUrl"`
}

type courseAdminTaskData struct {
	courseAdminTaskInput
	ID         int64           `json:"id"`
	Number     int             `json:"number"`
	Unit       string          `json:"unit"`
	Assessment json.RawMessage `json:"assessment"`
}

func (a *App) adminCourseTasks(w http.ResponseWriter, r *http.Request, _ int64) {
	rows, err := a.DB.QueryContext(r.Context(), `SELECT t.id,m.name,t.title,c.number`+currentCourseTasks+` ORDER BY c.number,t.id`)
	if err != nil {
		fail(w)
		return
	}
	defer rows.Close()
	tasks := []courseAdminTaskSummary{}
	for rows.Next() {
		var t courseAdminTaskSummary
		if err = rows.Scan(&t.ID, &t.Unit, &t.Title, &t.Number); err != nil {
			fail(w)
			return
		}
		tasks = append(tasks, t)
	}
	if rows.Err() != nil {
		fail(w)
		return
	}
	ok(w, tasks)
}

// Existing lessons carry the delivery paragraph as the final Markdown section.
// Pre-fill the separate fields at read time until an educator saves the task.
func splitCourseEditorText(body string) (string, string) {
	const heading = "\n## 交当前完整版本\n"
	body = "\n" + strings.ReplaceAll(body, "\r\n", "\n")
	index := strings.LastIndex(body, heading)
	if index < 0 {
		return strings.TrimSpace(body), ""
	}
	return strings.TrimSpace(body[:index]), strings.TrimSpace(body[index+len(heading):])
}

func (a *App) adminCourseTask(w http.ResponseWriter, r *http.Request, _ int64) {
	id, err := idParam(r)
	if err != nil {
		bad(w, "任务编号无效")
		return
	}
	var t courseAdminTaskData
	var requirements sql.NullString
	var spec string
	err = a.DB.QueryRowContext(r.Context(), `SELECT t.id,c.number,m.name,t.title,COALESCE(t.description,''),
		content.submission_requirements,COALESCE(content.video_url,''),c.spec`+currentCourseTasks+` AND t.id=?`, id).
		Scan(&t.ID, &t.Number, &t.Unit, &t.Title, &t.Tutorial, &requirements, &t.VideoURL, &spec)
	if err == sql.ErrNoRows {
		reply(w, 404, nil, "课程任务不存在")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	if requirements.Valid {
		t.SubmissionRequirements = requirements.String
	} else {
		t.Tutorial, t.SubmissionRequirements = splitCourseEditorText(t.Tutorial)
	}
	t.Assessment = json.RawMessage(spec)
	ok(w, t)
}

var biliBV = regexp.MustCompile(`^BV[A-Za-z0-9]{10}$`)
var biliAV = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
var biliPage = regexp.MustCompile(`^[1-9][0-9]{0,4}$`)

func canonicalCourseVideo(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", true
	}
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return "", false
	}
	query := u.Query()
	page := query.Get("p")
	var id string
	switch strings.ToLower(u.Hostname()) {
	case "bilibili.com", "www.bilibili.com", "m.bilibili.com":
		path := strings.TrimSuffix(u.EscapedPath(), "/")
		var found bool
		id, found = strings.CutPrefix(path, "/video/")
		if !found {
			return "", false
		}
	case "player.bilibili.com":
		if u.EscapedPath() != "/player.html" {
			return "", false
		}
		id = query.Get("bvid")
		if !biliBV.MatchString(id) && biliAV.MatchString(query.Get("aid")) {
			id = "av" + query.Get("aid")
		} else if !biliBV.MatchString(id) {
			return "", false
		}
		if page == "" {
			page = query.Get("page")
		}
	default:
		return "", false
	}
	if !biliBV.MatchString(id) && !(strings.HasPrefix(id, "av") && biliAV.MatchString(id[2:])) {
		return "", false
	}
	link := "https://www.bilibili.com/video/" + id
	if biliPage.MatchString(page) {
		link += "?p=" + page
	}
	return link, true
}

func (a *App) adminSaveCourseTask(w http.ResponseWriter, r *http.Request, user int64) {
	id, err := idParam(r)
	if err != nil {
		bad(w, "任务编号无效")
		return
	}
	var v courseAdminTaskInput
	if readJSON(w, r, &v, 1<<20) != nil {
		bad(w, "任务信息格式无效")
		return
	}
	v.Title = strings.TrimSpace(v.Title)
	v.Tutorial = strings.TrimSpace(v.Tutorial)
	v.SubmissionRequirements = strings.TrimSpace(v.SubmissionRequirements)
	if v.Title == "" || v.Tutorial == "" || !shortText(v.Title, 120) || !shortText(v.Tutorial, 65536) ||
		!shortText(v.SubmissionRequirements, 12000) || !shortText(v.VideoURL, 800) {
		bad(w, "请填写任务标题、图文教程，并检查内容长度")
		return
	}
	var valid bool
	if v.VideoURL, valid = canonicalCourseVideo(v.VideoURL); !valid {
		bad(w, "请填写 B 站视频页链接，例如 https://www.bilibili.com/video/BV…/")
		return
	}
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w)
		return
	}
	defer tx.Rollback()
	var levelID int64
	err = tx.QueryRowContext(r.Context(), `SELECT l.id`+currentCourseTasks+` AND t.id=?`, id).Scan(&levelID)
	if err == sql.ErrNoRows {
		reply(w, 404, nil, "课程任务不存在")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE tasks SET title=?,description=? WHERE id=?`, v.Title, v.Tutorial, id); err != nil {
		fail(w)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE levels SET name=? WHERE id=?`, v.Title, levelID); err != nil {
		fail(w)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE course_tasks SET spec=json_set(spec,'$.title',?) WHERE task_id=?`, v.Title, id); err != nil {
		fail(w)
		return
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO course_task_content(task_id,submission_requirements,video_url) VALUES(?,?,?)
		ON CONFLICT(task_id) DO UPDATE SET submission_requirements=excluded.submission_requirements,video_url=excluded.video_url`,
		id, v.SubmissionRequirements, v.VideoURL)
	if err != nil || tx.Commit() != nil {
		fail(w)
		return
	}
	a.adminCourseTask(w, r, user)
}
