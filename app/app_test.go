package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"web-letter/core"
)

const testKey = "0123456789abcdef0123456789abcdef"

func newTestApp(t *testing.T, dataDir string) *App {
	t.Helper()

	signer := core.NewSessionSigner([]byte(testKey), time.Hour)
	application, err := New(Config{
		DataDir:        dataDir,
		Assets:         fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("ok")}},
		URLSigner:      core.NewURLSigner([]byte(testKey), time.Minute),
		SessionBinding: signer.Binding,
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		ReloadInterval: time.Hour,
	})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	t.Cleanup(application.Close)

	return application
}

func writeLetterFile(t *testing.T, dataDir, content string) {
	t.Helper()

	path := filepath.Join(dataDir, "letter")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write letter: %v", err)
	}
}

func TestLetterReload(t *testing.T) {
	dataDir := t.TempDir()
	writeLetterFile(t, dataDir, "TITLE:第一版\nSIGN:署名\nPASSCODE:OLD\n\n正文\n")

	application := newTestApp(t, dataDir)

	letter, ok := application.Letter()
	if !ok || letter.Title != "第一版" {
		t.Fatalf("initial letter = %+v, ok = %v", letter, ok)
	}
	if matched, err := application.Authenticate(context.Background(), "OLD"); err != nil || !matched {
		t.Fatalf("authenticate old passcode: matched = %v, err = %v", matched, err)
	}
	oldBinding := application.SessionBinding()
	if oldBinding == "" {
		t.Fatal("empty session binding")
	}

	// 保留同样大小的改写也要被发现：热加载比对内容指纹，不依赖 mtime。
	writeLetterFile(t, dataDir, "TITLE:第二版\nSIGN:署名\nPASSCODE:NEW\n\n新正文\n")
	if err := application.Reload(); err != nil {
		t.Fatalf("reload letter: %v", err)
	}

	letter, ok = application.Letter()
	if !ok || letter.Title != "第二版" || letter.Content != "新正文" {
		t.Fatalf("reloaded letter = %+v, ok = %v", letter, ok)
	}
	if matched, _ := application.Authenticate(context.Background(), "OLD"); matched {
		t.Fatal("old passcode still accepted after reload")
	}
	if matched, err := application.Authenticate(context.Background(), "NEW"); err != nil || !matched {
		t.Fatalf("authenticate new passcode: matched = %v, err = %v", matched, err)
	}
	if application.SessionBinding() == oldBinding {
		t.Fatal("session binding did not change with the passcode")
	}
}

func TestReloadDetectsRewriteWithSameSize(t *testing.T) {
	dataDir := t.TempDir()
	writeLetterFile(t, dataDir, "TITLE:AAAA\nSIGN:署名\nPASSCODE:OLD\n\n正文\n")

	application := newTestApp(t, dataDir)

	writeLetterFile(t, dataDir, "TITLE:BBBB\nSIGN:署名\nPASSCODE:OLD\n\n正文\n")
	if err := application.Reload(); err != nil {
		t.Fatalf("reload letter: %v", err)
	}

	letter, _ := application.Letter()
	if letter.Title != "BBBB" {
		t.Fatalf("title = %q, want BBBB", letter.Title)
	}
}

func TestReadyRequiresLetter(t *testing.T) {
	dataDir := t.TempDir()
	application := newTestApp(t, dataDir)

	if err := application.Ready(); !errors.Is(err, ErrLetterUnavailable) {
		t.Fatalf("ready without letter: %v", err)
	}

	writeLetterFile(t, dataDir, "PASSCODE:OPEN\n\n正文\n")
	if err := application.Reload(); err != nil {
		t.Fatalf("reload letter: %v", err)
	}
	if err := application.Ready(); err != nil {
		t.Fatalf("ready with letter: %v", err)
	}
}

func TestReadyFailsWhenDiskLetterBreaks(t *testing.T) {
	dataDir := t.TempDir()
	writeLetterFile(t, dataDir, "PASSCODE:OPEN\n\n正文\n")

	application := newTestApp(t, dataDir)
	if err := application.Ready(); err != nil {
		t.Fatalf("ready with letter: %v", err)
	}

	writeLetterFile(t, dataDir, "TITLE:没有口令\n\n正文\n")
	if err := application.Reload(); err == nil {
		t.Fatal("expected reload to fail for a letter without PASSCODE")
	}
	if err := application.Ready(); err == nil {
		t.Fatal("expected ready to fail while the disk letter is broken")
	}

	// 旧内容继续可用，不因一次坏文件把页面打空。
	if _, ok := application.Letter(); !ok {
		t.Fatal("cached letter dropped after a broken reload")
	}
}

func TestReadyRecoversWhenLetterReturns(t *testing.T) {
	dataDir := t.TempDir()
	content := "PASSCODE:OPEN\n\n正文\n"
	writeLetterFile(t, dataDir, content)

	application := newTestApp(t, dataDir)
	if err := application.Ready(); err != nil {
		t.Fatalf("ready with letter: %v", err)
	}

	if err := os.Remove(filepath.Join(dataDir, "letter")); err != nil {
		t.Fatalf("remove letter: %v", err)
	}
	if err := application.Reload(); err == nil {
		t.Fatal("expected reload to fail for a missing letter")
	}
	if err := application.Ready(); err == nil {
		t.Fatal("expected ready to fail while the letter is missing")
	}

	// 原样放回：内容指纹没变，仍然要恢复就绪。
	writeLetterFile(t, dataDir, content)
	if err := application.Reload(); err != nil {
		t.Fatalf("reload restored letter: %v", err)
	}
	if err := application.Ready(); err != nil {
		t.Fatalf("ready after letter returned: %v", err)
	}
}

func TestAuthenticateWithoutLetter(t *testing.T) {
	application := newTestApp(t, t.TempDir())

	if _, err := application.Authenticate(context.Background(), "OPEN"); !errors.Is(err, ErrLetterUnavailable) {
		t.Fatalf("authenticate without letter: %v", err)
	}
}

func TestAssetURL(t *testing.T) {
	application := newTestApp(t, t.TempDir())

	for _, raw := range []string{"avatar.jpg", "/avatar.jpg"} {
		signed := application.AssetURL(raw)
		parsed, err := url.Parse(signed)
		if err != nil {
			t.Fatalf("parse signed url %q: %v", raw, err)
		}
		if parsed.Path != "/files/avatar.jpg" {
			t.Fatalf("signed path for %q = %q", raw, parsed.Path)
		}

		query := parsed.Query()
		if err := application.ValidateAssetURL(http.MethodGet, parsed.EscapedPath(), query.Get("sig"), query.Get("exp"), time.Now()); err != nil {
			t.Fatalf("validate signed asset url: %v", err)
		}
	}

	if got := application.AssetURL("https://example.com/a.jpg"); got != "https://example.com/a.jpg" {
		t.Fatalf("external url = %q", got)
	}
	if got := application.AssetURL("   "); got != "" {
		t.Fatalf("blank url = %q", got)
	}
}

func TestAssetURLRejectsEscapes(t *testing.T) {
	application := newTestApp(t, t.TempDir())

	for _, raw := range []string{"a\\..\\..\\letter", "../letter", "..", "a/../../letter", "//"} {
		if got := application.AssetURL(raw); got != "" {
			t.Fatalf("AssetURL(%q) = %q, want empty", raw, got)
		}
	}

	// 看起来像主机的值按本地相对路径处理，不会原样当成外链下发。
	if got := application.AssetURL("//evil.example/x"); !strings.HasPrefix(got, "/files/") {
		t.Fatalf("protocol-relative url = %q", got)
	}
}
