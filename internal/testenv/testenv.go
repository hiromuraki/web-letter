// Package testenv 搭一套临时数据目录与现成的 HTTP 服务，供外部测试包打整条链路。
package testenv

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"web-letter/api"
	"web-letter/app"
	"web-letter/core"
)

const (
	// DefaultPassCode 与 DefaultLetter 里的 PASSCODE 一致。
	DefaultPassCode = "OPEN123"

	// DefaultLetter 是一封最小的可用信件：头部、一个空行、两段正文。
	DefaultLetter = "TITLE:测试信件\nSIGN:署名\nAVATAR:avatar.txt\nMUSIC:music.txt\nPASSCODE:OPEN123\n\n第一段。\n\n第二段。\n"

	SessionKey = "test-session-signing-key-0123456789"
	URLKey     = "test-url-signature-key-0123456789"
)

// Env 是临时环境：数据目录、用例层实例与已启动的测试服务。
type Env struct {
	DataDir       string
	App           *app.App
	Server        *httptest.Server
	Assets        fstest.MapFS
	SessionSigner *core.SessionSigner
	URLSigner     *core.URLSigner
}

// New 建一个临时实例：信件与两份附件已就位，会话签名的有效期足够跑完测试。
func New(t *testing.T) *Env {
	t.Helper()

	dataDir := t.TempDir()
	writeFile(t, filepath.Join(dataDir, "letter"), DefaultLetter)
	writeFile(t, filepath.Join(dataDir, "files", "avatar.txt"), "avatar-bytes")
	writeFile(t, filepath.Join(dataDir, "files", "music.txt"), "music-bytes")

	assets := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><title>letter</title>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log(1)")},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	urlSigner := core.NewURLSigner([]byte(URLKey), 10*time.Minute)
	sessionSigner := core.NewSessionSigner([]byte(SessionKey), time.Hour)

	application, err := app.New(app.Config{
		DataDir:        dataDir,
		Assets:         assets,
		URLSigner:      urlSigner,
		SessionBinding: sessionSigner.Binding,
		Logger:         logger,
		ReloadInterval: time.Hour,
	})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	t.Cleanup(application.Close)

	handler, err := api.NewRouter(api.Options{
		App:                  application,
		Assets:               assets,
		SessionSigner:        sessionSigner,
		AuthFloor:            0,
		MaxAuthConcurrency:   4,
		MaxAPIConcurrency:    8,
		MaxStaticConcurrency: 8,
		Logger:               logger,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return &Env{
		DataDir:       dataDir,
		App:           application,
		Server:        server,
		Assets:        assets,
		SessionSigner: sessionSigner,
		URLSigner:     urlSigner,
	}
}

// Request 发一条请求并读完响应体；token 非空时带上会话。
func (e *Env) Request(t *testing.T, method, path, body, token string) (*http.Response, []byte) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	request, err := http.NewRequest(method, e.Server.URL+path, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	return e.Do(t, request)
}

// Do 发出已经组装好的请求并读完响应体。
func (e *Env) Do(t *testing.T, request *http.Request) (*http.Response, []byte) {
	t.Helper()

	response, err := e.Server.Client().Do(request)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer response.Body.Close()

	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}

	return response, payload
}

// Token 走一次认证，返回可用的会话 token。
func (e *Env) Token(t *testing.T) string {
	t.Helper()

	response, payload := e.Request(t, http.MethodPost, "/api/auth",
		`{"passCode":"`+DefaultPassCode+`"}`, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("auth status = %d, body = %s", response.StatusCode, payload)
	}

	var result struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode auth response: %v", err)
	}
	if result.Token == "" {
		t.Fatal("auth response has no token")
	}

	return result.Token
}

// WriteLetter 覆盖信件文件并立刻重载，返回新信件生效与否由调用方自行断言。
func (e *Env) WriteLetter(t *testing.T, content string) {
	t.Helper()

	writeFile(t, filepath.Join(e.DataDir, "letter"), content)

	if err := e.App.Reload(); err != nil {
		t.Fatalf("reload letter: %v", err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
