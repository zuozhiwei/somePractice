package curriculum

import (
	"archive/zip"
	"bytes"
	"embed"
	"errors"
	"io/fs"
	"strings"
)

//go:embed starter-files
var starterFiles embed.FS

func Starter(name string) ([]byte, error) {
	switch name {
	case "website", "javascript", "java", "servlet", "boot", "vue", "deployment":
	default:
		return nil, fs.ErrNotExist
	}
	folder := "starter-files/" + name
	root, err := fs.Sub(starterFiles, folder)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	err = fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		if strings.Contains(path, "/target/") || strings.Contains(path, "node_modules") {
			return errors.New("unexpected file in starter project")
		}
		f, err := z.Create(path)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	})
	if closeErr := z.Close(); err == nil {
		err = closeErr
	}
	return out.Bytes(), err
}
