package api

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"time"

	"skilltree-go/internal/curriculum"
)

func (a *App) courseStarter(w http.ResponseWriter, r *http.Request, user int64) {
	name := r.PathValue("name")
	data, err := curriculum.Starter(name)
	if errors.Is(err, fs.ErrNotExist) {
		reply(w, 404, nil, "起始包不存在")
		return
	}
	if err != nil {
		fail(w)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="course-`+name+`.zip"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "course-"+name+".zip", time.Time{}, bytes.NewReader(data))
}
