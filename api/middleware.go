package api

import (
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

// 认证请求体只有一段口令，4 KiB 已是很宽松的天花板。
const maxAPIRequestBodyBytes = 4 << 10

// 与语言无关的默认安全响应头。入口 HTML 没有内联脚本、没有外部引用，脚本与样式都是同源产物。
// style-src 的 'unsafe-inline' 留给纸张的动态 transform；media-src 供背景音乐使用。
// 信件里的头像与音乐允许写外部 https 地址，所以 img-src / media-src 放行 https:；
// 脚本与样式仍只允许同源产物。
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: https:; media-src 'self' https:; connect-src 'self'; font-src 'self'; object-src 'none'; " +
	"base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

func (s *server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Content-Security-Policy", contentSecurityPolicy)

		next.ServeHTTP(w, r)
	})
}

func (s *server) withBodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && strings.HasPrefix(r.URL.Path, "/api/") {
			r.Body = http.MaxBytesReader(w, r.Body, maxAPIRequestBodyBytes)
		}

		next.ServeHTTP(w, r)
	})
}

func (s *server) withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			s.logger().Error("panic recovered",
				"panic", fmt.Sprint(recovered),
				"path", r.URL.Path,
				"stack", string(debug.Stack()),
			)
			s.fail(w, r, failInternal)
		}()

		next.ServeHTTP(w, r)
	})
}

// statusRecorder 让访问日志拿到状态码与响应体字节数。
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(payload []byte) (int, error) {
	written, err := r.ResponseWriter.Write(payload)
	r.bytes += written

	return written, err
}

// withAccessLog：一条请求一行 JSON，时间戳由 handler 按运行环境时区输出 RFC 3339。
// /livez 由探针定时打，不记日志，免得把日志刷满。
func (s *server) withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == livezPath {
			next.ServeHTTP(w, r)
			return
		}

		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(recorder, r)

		s.logger().Info("request",
			"client_ip", s.clientIP(r),
			"method", r.Method,
			// 故意只记 path：?sig= 与 ?token= 之类的凭据不该落到日志里。
			"path", r.URL.Path,
			"status", recorder.status,
			"bytes", recorder.bytes,
			"duration_ms", time.Since(started).Milliseconds(),
			"lang", string(negotiateLanguage(r)),
		)
	})
}
