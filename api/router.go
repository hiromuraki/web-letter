// Package api 是 HTTP 层：路由、中间件、语言协商、探针与页面接口。
package api

import (
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"time"

	"web-letter/app"
	"web-letter/core"
	"web-letter/httpx"
)

// Options 是 HTTP 层需要的外部依赖。
type Options struct {
	App            *app.App
	Assets         fs.FS
	TrustedProxies []*net.IPNet
	// ReadyToken 为空表示 /readyz 不设门槛；设置后必须以 ?token= 命中。
	ReadyToken    string
	SessionSigner *core.SessionSigner
	AuthFloor     time.Duration

	MaxAuthConcurrency   int
	MaxAPIConcurrency    int
	MaxStaticConcurrency int

	Logger *slog.Logger
}

type server struct {
	opts Options
}

// NewRouter 挂上全部路由。每个不限制方法的路径都额外注册一条「方法不对也算匹配」的回退，
// 否则 ServeMux 只有在没有任何模式匹配时才回 405，而站点级 `/` 回退会把它变成 404。
func NewRouter(opts Options) (http.Handler, error) {
	if opts.App == nil {
		return nil, errors.New("app must not be nil")
	}
	if opts.Assets == nil {
		return nil, errors.New("assets must not be nil")
	}
	if opts.SessionSigner == nil {
		return nil, errors.New("session signer must not be nil")
	}
	if opts.Logger == nil {
		return nil, errors.New("logger must not be nil")
	}
	if opts.AuthFloor < 0 {
		return nil, errors.New("auth floor must not be negative")
	}
	if opts.MaxAuthConcurrency < 1 {
		return nil, errors.New("max auth concurrency must be at least 1")
	}
	if opts.MaxAPIConcurrency < 1 {
		return nil, errors.New("max api concurrency must be at least 1")
	}
	if opts.MaxStaticConcurrency < 1 {
		return nil, errors.New("max static concurrency must be at least 1")
	}

	s := &server{opts: opts}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth", s.handleAuth)
	mux.HandleFunc("/api/auth", s.methodNotAllowed("POST"))
	mux.HandleFunc("GET /api/letter", s.requireAuth(s.handleLetter))
	mux.HandleFunc("/api/letter", s.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("GET /files/", s.handleFile)
	mux.HandleFunc("/files/", s.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/files", s.handleNotFound)
	mux.HandleFunc("GET "+livezPath, s.handleLivez)
	mux.HandleFunc(livezPath, s.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("GET "+readyzPath, s.handleReadyz)
	mux.HandleFunc(readyzPath, s.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/api/", s.handleNotFound)
	mux.HandleFunc("/api", s.handleNotFound)
	mux.HandleFunc("/", s.handleStatic)

	limited := withConcurrencyLimits(
		newLimiter(opts.MaxAuthConcurrency, opts.Logger),
		newLimiter(opts.MaxAPIConcurrency, opts.Logger),
		newLimiter(opts.MaxStaticConcurrency, opts.Logger),
		newLimiter(readyzConcurrency, opts.Logger),
		s.withBodyLimit(mux),
	)

	return s.withAccessLog(s.withRecover(s.withSecurityHeaders(limited))), nil
}

func (s *server) clientIP(r *http.Request) string {
	return httpx.ClientIP(r, s.opts.TrustedProxies)
}

func (s *server) logger() *slog.Logger {
	return s.opts.Logger
}
