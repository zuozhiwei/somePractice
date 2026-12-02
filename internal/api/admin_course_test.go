package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"skilltree-go/internal/curriculum"
)

func TestAdminCourseTaskEdit(t *testing.T) {
	db, h := testApp(t)
	if _, err := db.Exec(`INSERT INTO users(id,username,password,role,level,total_xp)
		SELECT 2,'teacher',password,'TEACHER',0,0 FROM users WHERE id=1
		UNION ALL SELECT 3,'editor',password,'SUPERADMIN',0,0 FROM users WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	plan, err := curriculum.LoadFoundation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = plan.Publish(db, false, true); err != nil {
		t.Fatal(err)
	}
	student := loginToken(t, h)
	roles := []struct {
		id             int64
		username, role string
	}{{2, "teacher", "TEACHER"}, {3, "editor", "SUPERADMIN"}}
	tokens := make(map[string]string)
	for _, account := range roles {
		tokens[account.role], err = New(db).loginToken(account.id, account.username, account.role, testSessionVersion(t, db, account.id))
		if err != nil {
			t.Fatal(err)
		}
	}
	const collection = "/api/admin/course/tasks"
	admin := tokens["SUPERADMIN"]
	items := testResponse[[]courseAdminTaskSummary](t, call(h, "GET", collection, "", admin), http.StatusOK)
	if len(items) != 40 || items[0].Number != 1 || items[39].Number != 40 || items[0].Unit == "" {
		t.Fatalf("unexpected course task catalogue: %+v", items)
	}
	id := items[0].ID
	taskURL := fmt.Sprintf("%s/%d", collection, id)
	for _, unauthorized := range []string{student, tokens["TEACHER"]} {
		testResponse[any](t, call(h, "GET", collection, "", unauthorized), http.StatusForbidden)
		testResponse[any](t, call(h, "PUT", taskURL, `{"title":"Unauthorized"}`, unauthorized), http.StatusForbidden)
	}
	before := testResponse[courseAdminTaskData](t, call(h, "GET", taskURL, "", admin), http.StatusOK)
	if strings.Contains(before.Tutorial, "## 交当前完整版本") || before.SubmissionRequirements == "" || before.VideoURL != "" {
		t.Fatalf("existing tutorial and delivery instructions weren't split: %+v", before.courseAdminTaskInput)
	}
	input := courseAdminTaskInput{
		Title: "新的教程标题", Tutorial: "## 第一步\n\n打开编辑器。",
		SubmissionRequirements: "- 提交整个项目目录\n- 提交截图", VideoURL: "https://player.bilibili.com/player.html?bvid=BV1GJ411x7h7&page=2&share_source=test",
	}
	payload, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	withRuleChange := strings.TrimSuffix(string(payload), "}") + `,"assessment":{"mode":"manual"}}`
	testResponse[any](t, call(h, "PUT", taskURL, withRuleChange, admin), http.StatusBadRequest)
	withForeignVideo := strings.Replace(string(payload), "player.bilibili.com", "example.com", 1)
	testResponse[any](t, call(h, "PUT", taskURL, withForeignVideo, admin), http.StatusBadRequest)
	untouched := testResponse[courseAdminTaskData](t, call(h, "GET", taskURL, "", admin), http.StatusOK)
	if untouched.courseAdminTaskInput != before.courseAdminTaskInput {
		t.Fatalf("rejected changes were persisted: %+v", untouched.courseAdminTaskInput)
	}
	after := testResponse[courseAdminTaskData](t, call(h, "PUT", taskURL, string(payload), admin), http.StatusOK)
	input.VideoURL = "https://www.bilibili.com/video/BV1GJ411x7h7?p=2"
	if after.courseAdminTaskInput != input {
		t.Fatalf("editor returned %+v, expected %+v", after.courseAdminTaskInput, input)
	}
	var previousRule, currentRule curriculum.Assessment
	if err = json.Unmarshal(before.Assessment, &previousRule); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(after.Assessment, &currentRule); err != nil {
		t.Fatal(err)
	}
	previousRule.Title = input.Title
	if !reflect.DeepEqual(previousRule, currentRule) {
		t.Fatalf("content edit changed the assessment rule: %+v", currentRule)
	}
	var levelID int64
	if err := db.QueryRow(`SELECT level_id FROM tasks WHERE id=?`, id).Scan(&levelID); err != nil {
		t.Fatal(err)
	}
	type studentLevel struct {
		Name  string
		Tasks []struct {
			Title, Description, SubmissionRequirements, VideoURL string
		}
	}
	lesson := testResponse[studentLevel](t, call(h, "GET", fmt.Sprintf("/api/levels/%d", levelID), "", student), http.StatusOK)
	if lesson.Name != input.Title || len(lesson.Tasks) != 1 || lesson.Tasks[0].Title != input.Title ||
		lesson.Tasks[0].Description != input.Tutorial || lesson.Tasks[0].VideoURL != input.VideoURL ||
		lesson.Tasks[0].SubmissionRequirements != input.SubmissionRequirements {
		t.Fatalf("student lesson did not reload changes: %+v", lesson)
	}
	items = testResponse[[]courseAdminTaskSummary](t, call(h, "GET", collection, "", admin), http.StatusOK)
	if items[0].Title != input.Title {
		t.Fatalf("catalogue disagrees with changes: %+v", items[0])
	}
	testResponse[any](t, call(h, "PUT", fmt.Sprintf("/api/admin/tasks/%d", id), `{"levelId":`+fmt.Sprint(levelID)+`,"title":"Legacy edit"}`, admin), http.StatusConflict)
}

func TestCanonicalCourseVideo(t *testing.T) {
	const watch = "https://www.bilibili.com/video/"
	for _, tt := range []struct {
		input, want string
		valid       bool
	}{
		{"", "", true},
		{"https://m.bilibili.com/video/BV1GJ411x7h7/?spm_id_from=333&p=12#here", watch + "BV1GJ411x7h7?p=12", true},
		{"https://player.bilibili.com/player.html?aid=170001&page=2", watch + "av170001?p=2", true},
		{"https://player.bilibili.com/player.html?aid=170001&bvid=invalid", watch + "av170001", true},
		{"https://www.bilibili.com/video/BV1GJ411x7h7?p=0", watch + "BV1GJ411x7h7", true},
		{"https://www.bilibili.com.example.com/video/BV1GJ411x7h7", "", false},
		{"http://www.bilibili.com/video/BV1GJ411x7h7", "", false},
		{"https://b23.tv/abc123", "", false},
		{"https://www.bilibili.com/video/BV1GJ411x7h7/extra", "", false},
	} {
		if got, valid := canonicalCourseVideo(tt.input); got != tt.want || valid != tt.valid {
			t.Errorf("canonicalCourseVideo(%q) = %q, %v; want %q, %v", tt.input, got, valid, tt.want, tt.valid)
		}
	}
}
