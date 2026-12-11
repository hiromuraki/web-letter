package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"web-letter/core"
)

// filesPrefix 是附件路由前缀；签名覆盖的是含前缀的完整路径。
const filesPrefix = "/files/"

// handleFile 先验签、再读盘：签名不对与过期给不同错误码，失败的请求一律不碰文件系统。
func (s *server) handleFile(w http.ResponseWriter, r *http.Request) {
	method := r.Method
	if method == http.MethodHead {
		method = http.MethodGet
	}

	query := r.URL.Query()
	err := s.opts.App.ValidateAssetURL(method, r.URL.EscapedPath(), query.Get("sig"), query.Get("exp"), time.Now())
	if err != nil {
		s.logger().Warn("asset link rejected",
			"client_ip", s.clientIP(r),
			"path", r.URL.Path,
			"reason", err.Error(),
		)

		if errors.Is(err, core.ErrURLExpired) {
			s.fail(w, r, failFileExpired)

			return
		}

		s.fail(w, r, failFileSignature)

		return
	}

	name, ok := assetName(r.URL.Path)
	if !ok {
		s.fail(w, r, failNotFound)

		return
	}

	filesDir := s.opts.App.FilesDir()
	resolved := filepath.Join(filesDir, filepath.FromSlash(name))

	// 不信任上面的路径清洗结果：落到 files/ 之外一律当作不存在。
	relative, err := filepath.Rel(filesDir, resolved)
	if err != nil || filepath.IsAbs(relative) || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		s.fail(w, r, failNotFound)

		return
	}

	file, err := os.Open(resolved)
	if err != nil {
		s.fail(w, r, failNotFound)

		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.IsDir() {
		s.fail(w, r, failNotFound)

		return
	}

	// ServeContent 自带 Range、Last-Modified 与 304，音频拖动播放靠它。
	http.ServeContent(w, r, name, info.ModTime(), file)
}

// assetName 把请求路径收敛成附件目录内的相对路径：空段、.、.. 与反斜杠一律拒绝，
// 避免 path 与 filepath 对分隔符理解不同时逃出 files/。
func assetName(requestPath string) (string, bool) {
	if !strings.HasPrefix(requestPath, filesPrefix) {
		return "", false
	}

	relative := strings.TrimPrefix(requestPath, filesPrefix)
	if relative == "" || strings.HasSuffix(relative, "/") || strings.Contains(relative, "\\") {
		return "", false
	}

	segments := strings.Split(relative, "/")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return "", false
		}
	}

	return strings.Join(segments, "/"), true
}
