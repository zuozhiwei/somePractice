package curriculum

import (
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"skilltree-go/internal/store"
)

//go:embed foundation.json foundation-lessons/*.md
var foundationData embed.FS

const FoundationEdition = "web-fullstack-basics-2026-12"

// Assessment is the public, versioned contract for one delivery.
type Assessment struct {
	Number      int              `json:"number"`
	Title       string           `json:"title"`
	Description string           `json:"description"`
	Mode        string           `json:"mode"`
	Starter     string           `json:"starter"`
	Nodes       []AssessmentNode `json:"nodes"`
	Fields      []ExpectedField  `json:"fields"`
	Version     string           `json:"version"`
}

type AssessmentNode struct {
	Name     string `json:"name"`
	Action   string `json:"action"`
	Expected string `json:"expected"`
	Points   int    `json:"points"`
}

type ExpectedField struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Example string `json:"example"`
}

type Foundation struct {
	Title, Version string
	Projects       []foundationProject
	Tasks          []Assessment
	lessons        []foundationLesson
	checksum       string
}

type foundationProject struct {
	Last                           int
	Name, Description, Icon, Story string
}

type foundationLesson struct {
	body, reviewerGuide string
}

func LoadFoundation() (*Foundation, error) {
	raw, err := foundationData.ReadFile("foundation.json")
	if err != nil {
		return nil, err
	}
	p := new(Foundation)
	if err = json.Unmarshal(raw, p); err != nil {
		return nil, err
	}
	if p.Version != FoundationEdition || len(p.Projects) != 5 || len(p.Tasks) != 40 {
		return nil, fmt.Errorf("unexpected foundation edition or task count")
	}
	digest := sha256.New()
	digest.Write([]byte(strings.ReplaceAll(string(raw), "\r\n", "\n")))
	for i, last := range []int{5, 11, 19, 33, 40} {
		if p.Projects[i].Last != last || p.Projects[i].Name == "" {
			return nil, fmt.Errorf("invalid project %d", i+1)
		}
	}
	for i := range p.Tasks {
		t := &p.Tasks[i]
		t.Version = p.Version
		if t.Number != i+1 || t.Title == "" || len(t.Nodes) != 3 {
			return nil, fmt.Errorf("invalid task %d", i+1)
		}
		if t.Mode != "browser" && t.Mode != "script" && t.Mode != "manual" {
			return nil, fmt.Errorf("invalid assessment mode for task %d", t.Number)
		}
		for n, points := range []int{4, 3, 3} {
			if t.Nodes[n].Points != points || t.Nodes[n].Name == "" || t.Nodes[n].Expected == "" {
				return nil, fmt.Errorf("invalid assessment node in task %d", t.Number)
			}
		}
		markdown, err := foundationData.ReadFile(fmt.Sprintf("foundation-lessons/%02d.md", t.Number))
		if err != nil {
			return nil, err
		}
		body := strings.ReplaceAll(string(markdown), "\r\n", "\n")
		lesson, reviewer, ok := strings.Cut(body, "<!-- reviewer -->")
		if !ok || strings.TrimSpace(lesson) == "" || strings.TrimSpace(reviewer) == "" {
			return nil, fmt.Errorf("missing lesson content for task %d", t.Number)
		}
		fmt.Fprintf(digest, "\x00%d\x00%s", t.Number, body)
		p.lessons = append(p.lessons, foundationLesson{strings.TrimSpace(lesson), strings.TrimSpace(reviewer)})
	}
	p.checksum = fmt.Sprintf("%x", digest.Sum(nil))
	return p, nil
}

// Publish preserves the former learning records and creates a new set of IDs.
// Course contents with different contracts must never share a submission history.
func (p *Foundation) Publish(db *sql.DB, initialize, apply bool) (string, error) {
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(store.CourseSchema); err != nil {
		return "", err
	}
	var prior string
	err = tx.QueryRow("SELECT checksum FROM course_editions WHERE edition=?", p.Version).Scan(&prior)
	if err == nil {
		if prior != p.checksum {
			return "", fmt.Errorf("edition %s already exists with a different checksum", p.Version)
		}
		return "already published", nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}
	var populated bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM maps UNION ALL SELECT 1 FROM levels UNION ALL SELECT 1 FROM tutorials UNION ALL SELECT 1 FROM tasks)").Scan(&populated); err != nil {
		return "", err
	}
	if initialize == populated {
		return "", fmt.Errorf("use -init only for a database without course content")
	}
	if _, err = tx.Exec(`
		INSERT OR IGNORE INTO course_archive_maps SELECT id FROM maps WHERE is_builtin=1;
		INSERT OR IGNORE INTO course_archive_levels SELECT id FROM levels
			WHERE is_builtin=1 OR map_id IN (SELECT map_id FROM course_archive_maps);
		INSERT OR IGNORE INTO course_archive_tasks SELECT id FROM tasks
			WHERE is_builtin=1 OR level_id IN (SELECT level_id FROM course_archive_levels);
	`); err != nil {
		return "", err
	}
	if err = p.insertLessons(tx); err != nil {
		return "", err
	}
	if !apply {
		return "rehearsal passed", nil
	}
	if _, err = tx.Exec("INSERT INTO course_editions(edition,checksum) VALUES(?,?)", p.Version, p.checksum); err != nil {
		return "", err
	}
	return "published", tx.Commit()
}

func (p *Foundation) insertLessons(tx *sql.Tx) error {
	start := 0
	for index, project := range p.Projects {
		var mapID int64
		if err := tx.QueryRow(`INSERT INTO maps(name,icon,description,story,order_index,is_builtin)
			VALUES(?,?,?,?,?,1) RETURNING id`, project.Name, project.Icon, project.Description, project.Story, index+1).Scan(&mapID); err != nil {
			return fmt.Errorf("project %d: %w", index+1, err)
		}
		for i := start; i < project.Last; i++ {
			t, lesson := p.Tasks[i], p.lessons[i]
			if err := insertFoundationTask(tx, t, lesson, mapID, index+1, i-start+1); err != nil {
				return fmt.Errorf("task %02d: %w", t.Number, err)
			}
		}
		start = project.Last
	}
	return nil
}

func insertFoundationTask(tx *sql.Tx, t Assessment, lesson foundationLesson, mapID int64, tier, order int) error {
	var levelID, taskID int64
	if err := tx.QueryRow(`INSERT INTO levels(map_id,name,description,category,tier,order_index,xp_reward,prerequisite_level_ids,is_builtin)
		VALUES(?,?,?,'全栈基础',?,?,0,'[]',1) RETURNING id`, mapID, t.Title, t.Description, tier, order).Scan(&levelID); err != nil {
		return err
	}
	spec, err := json.Marshal(t)
	if err != nil {
		return err
	}
	rubric := make([]map[string]any, 0, len(t.Nodes))
	for _, node := range t.Nodes {
		rubric = append(rubric, map[string]any{"criteria": node.Name, "weight": node.Points * 10})
	}
	criteria, err := json.Marshal(rubric)
	if err != nil {
		return err
	}
	if err = tx.QueryRow(`INSERT INTO tasks(level_id,title,description,sort_order,xp_reward,ai_review_enabled,acceptance_criteria,is_builtin)
		VALUES(?,?,?,1,20,0,?,1) RETURNING id`, levelID, t.Title, lesson.body, string(criteria)).Scan(&taskID); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO course_tasks(task_id,edition,number,spec,reviewer_guide) VALUES(?,?,?,?,?)", taskID, t.Version, t.Number, string(spec), lesson.reviewerGuide); err != nil {
		return err
	}
	guide := "### 交付前再走一遍\n\n" +
		"打开你准备提交的目录，按任务页的 3 项标准逐条自测。把当前完整版本打包，" +
		"填写起始版本和运行方式。修改后用新的版本标记。\n\n" +
		"可沿用自己的上一个版本，也可以使用教师发布的对应起始包。使用起始包继续时，" +
		"之前未通过的任务仍会保留。\n\n" +
		"自动验收显示功能完成度。教师会结合这个版本的运行、源码和现场修改给出结论。"
	_, err = tx.Exec(`INSERT INTO tutorials(level_id,title,content,sort_order,is_builtin,updated_at)
		VALUES(?,?,?,0,1,datetime('now'))`, levelID, "交付操作指引", guide)
	return err
}
