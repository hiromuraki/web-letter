package api

import (
	"net/http"

	"web-letter/httpx"
)

// failure 是一类错误响应的全部事实：状态码、业务错误码、文案键。
type failure struct {
	status int
	code   string
	key    string
}

var (
	failInternal          = failure{http.StatusInternalServerError, "INTERNAL", "error.internal"}
	failMethodNotAllowed  = failure{http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "error.method-not-allowed"}
	failNotFound          = failure{http.StatusNotFound, "NOT_FOUND", "error.not-found"}
	failTooManyRequests   = failure{http.StatusServiceUnavailable, "TOO_MANY_REQUESTS", "error.too-many-requests"}
	failUnauthorized      = failure{http.StatusUnauthorized, "UNAUTHORIZED", "error.unauthorized"}
	failUnavailable       = failure{http.StatusServiceUnavailable, "UNAVAILABLE", "error.unavailable"}
	failRequestInvalid    = failure{http.StatusBadRequest, "REQUEST_INVALID", "error.request-invalid"}
	failRequestTooLarge   = failure{http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "error.request-too-large"}
	failPassCodeInvalid   = failure{http.StatusUnauthorized, "AUTH_PASSCODE_INVALID", "auth.passcode-invalid"}
	failLetterUnavailable = failure{http.StatusServiceUnavailable, "LETTER_UNAVAILABLE", "letter.unavailable"}
	failFileSignature     = failure{http.StatusForbidden, "FILES_SIGNATURE_INVALID", "files.signature-invalid"}
	failFileExpired       = failure{http.StatusForbidden, "FILES_URL_EXPIRED", "files.url-expired"}
)

func (s *server) fail(w http.ResponseWriter, r *http.Request, f failure) {
	httpx.WriteError(w, s.logger(), f.status, s.language(r), f.code, f.key)
}

func (s *server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	s.fail(w, r, failNotFound)
}

// methodNotAllowed 是那些「路径对、方法不对」的回退：Go 的 GET 模式同时接受 HEAD。
func (s *server) methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		s.fail(w, r, failMethodNotAllowed)
	}
}
