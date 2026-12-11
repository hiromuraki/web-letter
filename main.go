package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"web-letter/api"
	"web-letter/app"
	"web-letter/core"
	"web-letter/httpx"
)

// version 是构建时注入的版本号（-ldflags "-X main.version=..."），启动日志里的一条。
// 发版格式 vYYYY.MM.DD-x（x 是当日第 x 次发版，从 1 起）；本地直接构建时保持 dev。
var version = "dev"

// 退出码：0 正常停机；1 启动或运行失败；254 停机超时被强关。
// 本应用不持有数据库与文件句柄，255 这条路径不存在。
const (
	exitFailure        = 1
	exitForcedShutdown = 254

	shutdownTimeout      = 5 * time.Second
	sessionTTL           = 30 * 24 * time.Hour
	urlSignatureTTL      = time.Hour
	letterReloadInterval = 5 * time.Second
	authFloor            = 1 * time.Second
)

func main() {
	os.Exit(run())
}

func run() int {
	// 时区校验赶在第一条日志之前：名字写错时日志会先落成 UTC。
	if err := checkTimezone(); err != nil {
		fmt.Fprintln(os.Stderr, "startup failed:", err)

		return exitFailure
	}

	logger := newLogger(os.Stdout)

	if err := serve(logger); err != nil {
		logger.Error("server stopped with error", "error", err)

		return exitFailure
	}

	return 0
}

// newLogger 把结构化 JSON 写到 stdout，交给容器运行时收集。
func newLogger(output io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey {
				attr.Key = "timestamp"
			}

			return attr
		},
	}))
}

func serve(logger *slog.Logger) error {
	assets, err := distFS()
	if err != nil {
		return err
	}

	dataDir := env("DATA_DIR", "/data")

	sessionKey, err := secretKey("SESSION_SIGNING_KEY", 32)
	if err != nil {
		return err
	}

	urlKey, err := secretKey("URL_SIGNATURE_KEY", 32)
	if err != nil {
		return err
	}

	trustedProxies, err := httpx.TrustedProxies(env("TRUSTED_PROXIES", "127.0.0.1/32,::1/128"))
	if err != nil {
		return err
	}

	maxAuth, err := intInRange("MAX_AUTH_CONCURRENCY", 32, 1, 4096)
	if err != nil {
		return err
	}

	maxAPI, err := intInRange("MAX_API_CONCURRENCY", 128, 1, 4096)
	if err != nil {
		return err
	}

	maxStatic, err := intInRange("MAX_STATIC_CONCURRENCY", 64, 1, 4096)
	if err != nil {
		return err
	}

	readyToken, err := readyzToken()
	if err != nil {
		return err
	}

	address, err := listenAddress()
	if err != nil {
		return err
	}

	sessionSigner := core.NewSessionSigner(sessionKey, sessionTTL)

	application, err := app.New(app.Config{
		DataDir:        dataDir,
		Assets:         assets,
		URLSigner:      core.NewURLSigner(urlKey, urlSignatureTTL),
		SessionBinding: sessionSigner.Binding,
		Logger:         logger,
		ReloadInterval: letterReloadInterval,
	})
	if err != nil {
		return err
	}
	defer application.Close()

	handler, err := api.NewRouter(api.Options{
		App:                  application,
		Assets:               assets,
		TrustedProxies:       trustedProxies,
		ReadyToken:           readyToken,
		SessionSigner:        sessionSigner,
		AuthFloor:            authFloor,
		MaxAuthConcurrency:   maxAuth,
		MaxAPIConcurrency:    maxAPI,
		MaxStaticConcurrency: maxStatic,
		Logger:               logger,
	})
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}

	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	logger.Info("server started",
		"addr", listener.Addr().String(),
		"data_dir", dataDir,
		"start_at", time.Now().Format(time.RFC3339),
		"version", version,
	)

	// 只取第一个停止信号：之后再来的 SIGINT/SIGTERM 留在 channel 里丢掉，
	// 免得第二次信号打断正在进行的优雅停机。
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)

	failed := make(chan error, 1)
	go func() {
		failed <- server.Serve(listener)
	}()

	select {
	case err := <-failed:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}

		return err
	case received := <-signals:
		logger.Info("shutdown signal received", "signal", received.String())

		shutdown, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := server.Shutdown(shutdown); err != nil {
			// 期限内没停干净：强关并立刻退出，由 254 表明是异常停机。
			_ = server.Close()
			logger.Error("shutdown timed out", "signal", received.String(), "error", err)

			os.Exit(exitForcedShutdown)
		}

		logger.Info("server shutdown",
			"signal", received.String(),
			"stop_at", time.Now().Format(time.RFC3339),
		)

		return nil
	}
}

// checkTimezone 校验 TZ：没设就沿用运行环境的时区；设了就必须是 Go 认得的地名。
func checkTimezone() error {
	name := os.Getenv("TZ")
	if name == "" {
		return nil
	}
	if _, err := time.LoadLocation(name); err != nil {
		return fmt.Errorf("TZ is not a valid time zone name %q: %w", name, err)
	}

	return nil
}

func listenAddress() (string, error) {
	host := env("HOST", "0.0.0.0")
	if net.ParseIP(host) == nil {
		return "", fmt.Errorf("env HOST must be an ip address, got %q", host)
	}

	port, err := intInRange("PORT", 8080, 1, 65535)
	if err != nil {
		return "", err
	}

	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}

var (
	secretPattern      = regexp.MustCompile(`^[A-Za-z0-9_]{32,64}$`)
	readyzTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_]{16,64}$`)
)

// secretKey 读一段 32–64 位的密钥；没配就临时生成一份，读完立刻从进程环境里抹掉。
func secretKey(name string, size int) ([]byte, error) {
	raw := os.Getenv(name)
	os.Unsetenv(name)

	if raw == "" {
		key := make([]byte, size)
		if _, err := rand.Read(key); err != nil {
			return nil, fmt.Errorf("generate %s: %w", name, err)
		}

		return key, nil
	}
	if !secretPattern.MatchString(raw) {
		return nil, errors.New("env " + name + " must be 32-64 characters of letters, digits or underscore")
	}

	return []byte(raw), nil
}

// readyzToken 为空表示 /readyz 不设门槛；设了就必须是 16–64 位的字母、数字或下划线。
func readyzToken() (string, error) {
	token := os.Getenv("READYZ_TOKEN")
	os.Unsetenv("READYZ_TOKEN")

	if token == "" {
		return "", nil
	}
	if !readyzTokenPattern.MatchString(token) {
		return "", errors.New("env READYZ_TOKEN must be 16-64 characters of letters, digits or underscore")
	}

	return token, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}

// intInRange 用于启动时必须合法的数字配置：解析不了或越界都当场拒绝启动。
func intInRange(key string, fallback, min, max int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, errors.New("env " + key + " must be an integer, got " + strconv.Quote(raw))
	}
	if value < min || value > max {
		return 0, fmt.Errorf("env %s must be within [%d, %d], got %d", key, min, max, value)
	}

	return value, nil
}
