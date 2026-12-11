package api

import (
	"log/slog"
	"net/http"
	"strings"

	"web-letter/httpx"
)

// /readyz 的闸门容量固定：它只给内部探针用，并发预期极低，所以不做成环境变量。
const readyzConcurrency = 4

// limiter 是一个固定容量的信号量：满了立刻 503，不排队——排队只是把内存压力换成延迟。
type limiter struct {
	slots  chan struct{}
	logger *slog.Logger
}

func newLimiter(max int, logger *slog.Logger) *limiter {
	return &limiter{slots: make(chan struct{}, max), logger: logger}
}

func (l *limiter) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case l.slots <- struct{}{}:
			defer func() { <-l.slots }()
			next.ServeHTTP(w, r)
		default:
			w.Header().Set("Retry-After", "1")
			httpx.WriteError(w, l.logger, failTooManyRequests.status, negotiateLanguage(r),
				failTooManyRequests.code, failTooManyRequests.key)
		}
	})
}

// withConcurrencyLimits 按路径分发到各自的信号量：认证、业务接口、静态文件、/readyz；
// /livez 不设闸——它只是个「进程还在」的廉价应答，必须恒 200。
func withConcurrencyLimits(auth, api, static, readyz *limiter, next http.Handler) http.Handler {
	authHandler := auth.wrap(next)
	apiHandler := api.wrap(next)
	staticHandler := static.wrap(next)
	readyzHandler := readyz.wrap(next)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == livezPath:
			next.ServeHTTP(w, r)
		case r.URL.Path == readyzPath:
			readyzHandler.ServeHTTP(w, r)
		case r.URL.Path == authPath:
			authHandler.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/"):
			apiHandler.ServeHTTP(w, r)
		default:
			staticHandler.ServeHTTP(w, r)
		}
	})
}
