package api

import "net/http"

type archivedChapter struct {
	ID     int64            `json:"id"`
	Name   string           `json:"name"`
	Levels []archivedLesson `json:"levels"`
}

type archivedLesson struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Progress string `json:"progress"`
}

func (a *App) courseArchive(w http.ResponseWriter, r *http.Request, user int64) {
	rows, err := a.DB.QueryContext(r.Context(), `SELECT COALESCE(m.id,0),COALESCE(m.name,'其他归档任务'),l.id,l.name,COALESCE(p.status,'')
		FROM course_archive_levels archive JOIN levels l ON l.id=archive.level_id
		LEFT JOIN maps m ON m.id=l.map_id
		LEFT JOIN user_level_progress p ON p.level_id=l.id AND p.user_id=?
		ORDER BY m.order_index,m.id,l.order_index,l.id`, user)
	if err != nil {
		fail(w)
		return
	}
	defer rows.Close()
	chapters := []archivedChapter{}
	for rows.Next() {
		var id int64
		var name string
		var level archivedLesson
		if err = rows.Scan(&id, &name, &level.ID, &level.Title, &level.Progress); err != nil {
			fail(w)
			return
		}
		if len(chapters) == 0 || chapters[len(chapters)-1].ID != id {
			chapters = append(chapters, archivedChapter{ID: id, Name: name})
		}
		index := len(chapters) - 1
		chapters[index].Levels = append(chapters[index].Levels, level)
	}
	if rows.Err() != nil {
		fail(w)
		return
	}
	okLearning(w, r, chapters)
}
