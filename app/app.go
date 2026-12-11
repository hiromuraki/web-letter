// Package app 是用例层：信件热加载、口令校验与附件链接签名。
package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"web-letter/core"
)

const (
	letterFileName = "letter"
	filesDirName   = "files"
	probePattern   = ".probe-*"

	// maxLetterBytes 限制信件文件大小：几十 KB 足够，超过它必然是异常文件。
	maxLetterBytes = 4 << 20

	// hashSlots 限制同时在算的 Argon2id 数量：每次约 19 MiB，4 路就是峰值上限。
	hashSlots = 4
)

// ErrLetterUnavailable 表示当前没有可用信件：文件不存在、还没载入或解析失败。
var ErrLetterUnavailable = errors.New("letter unavailable")

// Config 是应用启动时需要的全部外部输入。
type Config struct {
	DataDir        string
	Assets         fs.FS
	URLSigner      *core.URLSigner
	SessionBinding func(secret string) string
	Logger         *slog.Logger
	ReloadInterval time.Duration
}

// App 持有信件缓存；磁盘上的内容变了才重新解析，请求路径上不做 IO。
type App struct {
	cfg        Config
	letterPath string
	filesDir   string

	mu              sync.RWMutex
	letter          *core.Letter
	passHash        string
	sessionBinding  string
	seenDigest      [sha256.Size]byte
	seenAny         bool
	loadedDigest    [sha256.Size]byte
	loadedAny       bool
	loadErr         error
	lastReportedErr string

	hashes chan struct{}
	stop   chan struct{}
	done   chan struct{}
}

// New 校验数据目录、载入一次信件并开始定时热加载。
//
// 信件文件缺席不算启动失败：它能被后补进来，就绪状态由 /readyz 如实反映。
func New(cfg Config) (*App, error) {
	if strings.TrimSpace(cfg.DataDir) == "" {
		return nil, errors.New("data dir must not be empty")
	}
	if cfg.Assets == nil {
		return nil, errors.New("assets must not be nil")
	}
	if cfg.URLSigner == nil {
		return nil, errors.New("url signer must not be nil")
	}
	if cfg.SessionBinding == nil {
		return nil, errors.New("session binding must not be nil")
	}
	if cfg.Logger == nil {
		return nil, errors.New("logger must not be nil")
	}
	if cfg.ReloadInterval <= 0 {
		return nil, errors.New("reload interval must be positive")
	}

	dataDir, err := prepareDataDir(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	cfg.DataDir = dataDir

	filesDir := filepath.Join(dataDir, filesDirName)
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return nil, fmt.Errorf("create files dir: %w", err)
	}
	if err := os.Chmod(filesDir, 0o700); err != nil {
		return nil, fmt.Errorf("tighten files dir permissions: %w", err)
	}

	entries, err := fs.ReadDir(cfg.Assets, ".")
	if err != nil {
		return nil, fmt.Errorf("frontend assets: %w", err)
	}
	if len(entries) == 0 {
		return nil, errors.New("frontend assets are empty")
	}

	application := &App{
		cfg:        cfg,
		letterPath: filepath.Join(dataDir, letterFileName),
		filesDir:   filesDir,
		hashes:     make(chan struct{}, hashSlots),
	}

	if err := application.load(); err != nil {
		application.lastReportedErr = err.Error()

		if errors.Is(err, fs.ErrNotExist) {
			cfg.Logger.Warn("letter not found yet", "path", application.letterPath)
		} else {
			cfg.Logger.Error("initial letter load failed", "error", err)
		}
	}

	application.start()

	return application, nil
}

// Close 停掉热加载循环；只应在服务退出时调用一次。
func (a *App) Close() {
	close(a.stop)
	<-a.done
}

// Reload 重读磁盘上的信件；内容未变时什么都不做，读取或解析失败时保留旧内容。
func (a *App) Reload() error {
	err := a.load()
	if err == nil {
		a.mu.Lock()
		a.lastReportedErr = ""
		a.mu.Unlock()

		return nil
	}

	// 同一份坏内容只报一次：定时器每 5 秒都会重试，不能把日志刷满。
	message := err.Error()
	a.mu.Lock()
	changed := message != a.lastReportedErr
	a.lastReportedErr = message
	a.mu.Unlock()

	if changed {
		a.cfg.Logger.Warn("letter reload failed", "error", err)
	}

	return err
}

// Letter 返回当前信件的一份拷贝；没有可用信件时第二个返回值为 false。
func (a *App) Letter() (core.Letter, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.letter == nil {
		return core.Letter{}, false
	}

	return *a.letter, true
}

// SessionBinding 是当前口令对应的会话绑定值；没有信件时为空。
func (a *App) SessionBinding() string {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.sessionBinding
}

// Authenticate 校验口令；Argon2id 同时在算的数量由信号量限制。
func (a *App) Authenticate(ctx context.Context, passCode string) (bool, error) {
	a.mu.RLock()
	hash := a.passHash
	a.mu.RUnlock()

	if hash == "" {
		return false, ErrLetterUnavailable
	}

	select {
	case a.hashes <- struct{}{}:
		defer func() { <-a.hashes }()
	case <-ctx.Done():
		return false, ctx.Err()
	}

	return core.VerifySecret(passCode, hash)
}

// AssetURL 把信件里的资源值转成可用 URL：http(s) 与 data: 原样返回，其余按 files/ 下的相对路径签成短时链接。
func (a *App) AssetURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "data:") {
		return trimmed
	}

	relative, ok := localAssetPath(trimmed)
	if !ok {
		return ""
	}

	// 签名必须覆盖 URL 里实际出现的转义形式，否则带空格或非 ASCII 的文件名永远验不过。
	assetPath := (&url.URL{Path: "/files/" + relative}).EscapedPath()
	signature, expires := a.cfg.URLSigner.Sign(http.MethodGet, assetPath, time.Now())

	return assetPath + "?sig=" + signature + "&exp=" + strconv.FormatInt(expires, 10)
}

// localAssetPath 只接受 files/ 下的单层或多层普通路径：反斜杠与 .. 段一律拒绝。
func localAssetPath(raw string) (string, bool) {
	if strings.ContainsAny(raw, "\\") {
		return "", false
	}

	segments := strings.Split(strings.TrimLeft(raw, "/"), "/")
	cleaned := make([]string, 0, len(segments))

	for _, segment := range segments {
		switch segment {
		case "", ".":
			continue
		case "..":
			return "", false
		}

		cleaned = append(cleaned, segment)
	}

	if len(cleaned) == 0 {
		return "", false
	}

	return strings.Join(cleaned, "/"), true
}

// ValidateAssetURL 校验附件链接的签名与有效期。
func (a *App) ValidateAssetURL(method, assetPath, signature, expires string, now time.Time) error {
	return a.cfg.URLSigner.Validate(method, assetPath, signature, expires, now)
}

// FilesDir 是附件目录，由 HTTP 层按文件名读取。
func (a *App) FilesDir() string {
	return a.filesDir
}

// Ready 是 /readyz 的判据：信件已载入且磁盘内容可解析、数据目录可写、权限已收紧、
// 前端入口在二进制里。
func (a *App) Ready() error {
	a.mu.RLock()
	loaded := a.letter != nil
	loadErr := a.loadErr
	a.mu.RUnlock()

	if !loaded {
		return ErrLetterUnavailable
	}
	if loadErr != nil {
		return fmt.Errorf("letter: %w", loadErr)
	}
	if err := probeWritable(a.cfg.DataDir); err != nil {
		return fmt.Errorf("data dir: %w", err)
	}
	if err := a.checkPermissions(); err != nil {
		return err
	}
	if _, err := fs.Stat(a.cfg.Assets, "index.html"); err != nil {
		return fmt.Errorf("frontend assets: %w", err)
	}

	return nil
}

func (a *App) start() {
	a.stop = make(chan struct{})
	a.done = make(chan struct{})

	go func() {
		defer close(a.done)

		ticker := time.NewTicker(a.cfg.ReloadInterval)
		defer ticker.Stop()

		for {
			select {
			case <-a.stop:
				return
			case <-ticker.C:
				_ = a.Reload()
			}
		}
	}()
}

// load 只在内容指纹变化时真正解析：改文件却不改 mtime 的写法（cp -p、容器卷恢复）也能被发现。
func (a *App) load() error {
	content, err := readLetterFile(a.letterPath)
	if err != nil {
		a.mu.Lock()
		a.loadErr = err
		a.mu.Unlock()

		return err
	}

	digest := sha256.Sum256(content)

	a.mu.RLock()
	unchanged := a.seenAny && digest == a.seenDigest
	// 同一份内容曾经成功载入过（文件删掉又原样放回）：内容没变，错误要跟着清掉。
	previouslyLoaded := a.loadedAny && digest == a.loadedDigest
	a.mu.RUnlock()
	if unchanged {
		if previouslyLoaded {
			a.mu.Lock()
			a.loadErr = nil
			a.mu.Unlock()
		}

		return nil
	}

	letter, err := core.ParseLetter(bytes.NewReader(content))
	if err != nil {
		a.recordFailure(digest, fmt.Errorf("parse %s: %w", a.letterPath, err))

		return err
	}

	hash, err := core.HashSecret(letter.PassCode)
	if err != nil {
		a.recordFailure(digest, fmt.Errorf("hash passcode: %w", err))

		return err
	}

	binding := a.cfg.SessionBinding(letter.PassCode)
	// 明文口令不再留在进程内存里，只保留摘要与绑定值。
	letter.PassCode = ""

	if err := os.Chmod(a.letterPath, 0o600); err != nil {
		a.recordFailure(digest, fmt.Errorf("tighten letter permissions: %w", err))

		return err
	}

	a.mu.Lock()
	a.letter = &letter
	a.passHash = hash
	a.sessionBinding = binding
	a.seenDigest = digest
	a.seenAny = true
	a.loadedDigest = digest
	a.loadedAny = true
	a.loadErr = nil
	a.mu.Unlock()

	a.cfg.Logger.Info("letter loaded", "path", a.letterPath, "bytes", len(content))

	return nil
}

// recordFailure 记住「这份内容不可用」，避免同一条错误每 5 秒重报一次；
// 内容再变时指纹不同，会重新解析。
func (a *App) recordFailure(digest [sha256.Size]byte, err error) {
	a.mu.Lock()
	a.seenDigest = digest
	a.seenAny = true
	a.loadErr = err
	a.mu.Unlock()
}

// checkPermissions 在 Unix 上断言权限位；Windows 的模型不同，跳过。
func (a *App) checkPermissions() error {
	if runtime.GOOS == "windows" {
		return nil
	}

	dirInfo, err := os.Stat(a.cfg.DataDir)
	if err != nil {
		return fmt.Errorf("data dir: %w", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		return fmt.Errorf("data dir permissions are %o, want 700", perm)
	}

	letterInfo, err := os.Stat(a.letterPath)
	if err != nil {
		return fmt.Errorf("letter: %w", err)
	}
	if perm := letterInfo.Mode().Perm(); perm != 0o600 {
		return fmt.Errorf("letter permissions are %o, want 600", perm)
	}

	return nil
}

// prepareDataDir 要求目录已存在、可写，并把它收紧成 0700。
func prepareDataDir(raw string) (string, error) {
	dir := filepath.Clean(strings.TrimSpace(raw))

	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("data dir %q: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("data dir %q is not a directory", dir)
	}

	if err := os.Chmod(dir, 0o700); err != nil {
		return "", fmt.Errorf("tighten data dir permissions: %w", err)
	}
	if err := probeWritable(dir); err != nil {
		return "", fmt.Errorf("data dir %q is not writable: %w", dir, err)
	}

	return dir, nil
}

// probeWritable 用一次写入再删除确认目录真的可写；探针文件带随机后缀，
// 并发探活时不会互相覆盖。
func probeWritable(dir string) error {
	probe, err := os.CreateTemp(dir, probePattern)
	if err != nil {
		return err
	}

	probePath := probe.Name()
	if err := probe.Close(); err != nil {
		_ = os.Remove(probePath)

		return err
	}

	return os.Remove(probePath)
}

// readLetterFile 读信件并限制大小，避免一个异常大文件把内存吃光。
func readLetterFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxLetterBytes+1))
	if err != nil {
		return nil, err
	}
	if len(content) > maxLetterBytes {
		return nil, fmt.Errorf("letter exceeds %d bytes", maxLetterBytes)
	}

	return content, nil
}
