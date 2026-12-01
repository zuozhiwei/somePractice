package api

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"skilltree-go/internal/curriculum"
)

const (
	maxSource              = 16 << 20
	maxDelivery            = 80 << 20
	maxDraftBytes          = 300 << 20
	maxPlatformBytes int64 = 8 << 30
)

var commitPattern = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
var versionPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,40}$`)

type courseDelivery struct {
	Version      string            `json:"version"`
	Starter      string            `json:"starter"`
	RepoURL      string            `json:"repoUrl,omitempty"`
	Commit       string            `json:"commit,omitempty"`
	FrontendURL  string            `json:"frontendUrl,omitempty"`
	BackendURL   string            `json:"backendUrl,omitempty"`
	Deployment   string            `json:"deployment,omitempty"`
	Note         string            `json:"note,omitempty"`
	Expected     map[string]string `json:"expected,omitempty"`
	Digest       string            `json:"digest,omitempty"`
	BrowserNodes []nodeResult      `json:"browserNodes,omitempty"`
}

func validatedURL(value string, repo bool) bool {
	u, err := url.Parse(value)
	return err == nil && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" &&
		(u.Scheme == "https" || (!repo && u.Scheme == "http")) && (!repo || u.Path != "")
}

func (d *courseDelivery) validate(spec curriculum.Assessment, hasFile bool) error {
	d.Version = strings.TrimSpace(d.Version)
	d.Starter = strings.TrimSpace(d.Starter)
	if !versionPattern.MatchString(d.Version) || d.Starter == "" || !shortText(d.Starter, 180) {
		return errors.New("请填写版本标记和起始版本")
	}
	if d.RepoURL != "" || d.Commit != "" || !hasFile {
		if hasFile || !validatedURL(d.RepoURL, true) || !shortText(d.RepoURL, 600) || !commitPattern.MatchString(d.Commit) {
			return errors.New("请选择源码包，或填写 HTTPS 仓库地址和完整的 40 位提交 ID")
		}
		d.Commit = strings.ToLower(d.Commit)
	}
	for _, s := range []string{d.FrontendURL, d.BackendURL} {
		if s != "" && (!shortText(s, 500) || !validatedURL(s, false)) {
			return errors.New("运行地址应为不含登录信息、查询参数或片段的 HTTP 或 HTTPS 地址")
		}
	}
	if !shortText(d.Note, 2000) || !shortText(d.Deployment, 200) {
		return errors.New("运行说明或部署标识过长")
	}
	// A pinned repository is a teacher-inspected artifact; the platform never clones it.
	if !hasFile {
		d.Digest = ""
		d.BrowserNodes = nil
	}
	if len(d.BrowserNodes) > 0 || (hasFile && spec.Mode == "browser") || (hasFile && spec.Number == 12) {
		if len(d.Expected) != len(spec.Fields) {
			return errors.New("请确认验收所需的预期文字")
		}
		for _, field := range spec.Fields {
			value := strings.TrimSpace(d.Expected[field.Key])
			if value == "" || !shortText(value, 200) {
				return fmt.Errorf("请填写%s", field.Label)
			}
			d.Expected[field.Key] = value
		}
	}
	return nil
}

type incomingArtifact struct {
	name, hash, temp string
	size             int64
}

func courseWorkDir() string {
	if dir := os.Getenv("SKILLTREE_WORK_DIR"); dir != "" {
		return dir
	}
	db := os.Getenv("SKILLTREE_DB")
	if db == "" {
		db = filepath.Join("data", "skilltree.db")
	}
	return filepath.Join(filepath.Dir(db), "course-work")
}

func receiveDelivery(w http.ResponseWriter, r *http.Request, spec curriculum.Assessment) (courseDelivery, *incomingArtifact, error) {
	var delivery courseDelivery
	limit := int64(maxSource)
	if spec.Mode == "manual" {
		limit = maxDelivery
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit+(64<<10))
	reader, err := r.MultipartReader()
	if err != nil {
		return delivery, nil, errors.New("请选择一个 HTML 或 ZIP 源码包，或者提交固定仓库版本")
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "delivery" || part.FileName() != "" {
		return delivery, nil, errors.New("缺少作品版本信息")
	}
	if err = json.NewDecoder(io.LimitReader(part, 24<<10)).Decode(&delivery); err != nil {
		return delivery, nil, errors.New("作品版本信息格式无效")
	}
	extra, err := reader.NextPart()
	if err == io.EOF {
		return delivery, nil, delivery.validate(spec, false)
	}
	if err != nil || extra.FormName() != "artifact" || extra.FileName() == "" {
		return delivery, nil, errors.New("请选择唯一的源码包")
	}
	if err = delivery.validate(spec, true); err != nil {
		return delivery, nil, err
	}
	artifact, err := receiveArtifact(extra, extra.FileName(), spec.Number, limit)
	if err != nil {
		return delivery, nil, err
	}
	if _, err = reader.NextPart(); err != io.EOF {
		_ = os.Remove(artifact.temp)
		return delivery, nil, errors.New("每次只能提交一个完整版本")
	}
	return delivery, artifact, nil
}

func receiveArtifact(source io.Reader, name string, number int, limit int64) (*incomingArtifact, error) {
	ext := strings.ToLower(path.Ext(name))
	if !shortText(name, 180) || strings.ContainsAny(name, "/\\") || strings.IndexFunc(name, unicode.IsControl) >= 0 ||
		(ext != ".zip" && !(number == 1 && ext == ".html")) {
		return nil, errors.New("请上传 ZIP，任务 01 也可上传 index.html")
	}
	if ext == ".html" && !strings.EqualFold(name, "index.html") {
		return nil, errors.New("网页入口文件名须为 index.html")
	}
	dir := courseWorkDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, errors.New("暂时无法保存作品")
	}
	file, err := os.CreateTemp(dir, "upload-*")
	if err != nil {
		return nil, errors.New("暂时无法保存作品")
	}
	keep := false
	defer func() {
		_ = file.Close()
		if !keep {
			_ = os.Remove(file.Name())
		}
	}()
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, digest), io.LimitReader(source, limit+1))
	if err != nil || size == 0 || size > limit {
		return nil, fmt.Errorf("作品包为空、未传完或超过 %d MiB", limit>>20)
	}
	if ext == ".zip" {
		if err = validateZip(file, size); err != nil {
			return nil, err
		}
	} else {
		data, err := os.ReadFile(file.Name())
		if err != nil || !utf8.Valid(data) {
			return nil, errors.New("请用 UTF-8 保存 index.html")
		}
	}
	if err = file.Sync(); err != nil {
		return nil, errors.New("暂时无法保存作品")
	}
	if err = file.Close(); err != nil {
		return nil, errors.New("暂时无法保存作品")
	}
	keep = true
	return &incomingArtifact{name: name, hash: hex.EncodeToString(digest.Sum(nil)), temp: file.Name(), size: size}, nil
}

func validateZip(r io.ReaderAt, size int64) error {
	archive, err := zip.NewReader(r, size)
	if err != nil || len(archive.File) == 0 || len(archive.File) > 2000 {
		return errors.New("ZIP 无法读取或文件数超过 2000")
	}
	seen := map[string]bool{}
	var expanded uint64
	for _, file := range archive.File {
		name := strings.TrimSuffix(file.Name, "/")
		validName := name != "" && name != "." && name != ".." && !strings.HasPrefix(name, "/") &&
			!strings.HasPrefix(name, "../") && path.Clean(name) == name && !strings.ContainsAny(name, ":\\\x00") && utf8.ValidString(name)
		for _, section := range strings.Split(name, "/") {
			if strings.EqualFold(section, "node_modules") || strings.EqualFold(section, ".git") {
				return errors.New("源码包请移除 node_modules 和 .git 目录")
			}
		}
		key := strings.ToLower(name)
		if !validName || seen[key] || file.Flags&1 != 0 || !file.Mode().IsRegular() && !file.FileInfo().IsDir() {
			return errors.New("ZIP 含有重复路径、特殊文件或加密成员，请重新压缩")
		}
		seen[key] = true
		if file.UncompressedSize64 > 128<<20 || expanded+file.UncompressedSize64 > 256<<20 {
			return errors.New("ZIP 解压后超过 256 MiB，移除缓存或改交固定仓库版本")
		}
		expanded += file.UncompressedSize64
	}
	return nil
}

func courseArtifactPath(id string) string { return filepath.Join(courseWorkDir(), id+".work") }

func serveCourseArtifact(w http.ResponseWriter, r *http.Request, id, name string) {
	if name == "" {
		reply(w, 404, nil, "该版本使用固定仓库提交")
		return
	}
	if !attemptIDPattern.MatchString(id) {
		reply(w, 404, nil, "作品不存在")
		return
	}
	f, err := os.Open(courseArtifactPath(id))
	if err != nil {
		reply(w, 404, nil, "作品包不可用")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		fail(w)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, info.ModTime(), f)
}
