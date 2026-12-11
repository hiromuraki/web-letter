package api

import (
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"web-letter/app"
	"web-letter/httpx"
)

const (
	authPath = "/api/auth"
	// maxPassCodeLength 与手写口令的规模一致，超过它必然是异常请求。
	maxPassCodeLength = 64
	// authFloorJitter 是认证步骤随机延迟的上限：成功与失败、这一次与下一次都对不齐。
	authFloorJitter = 200 * time.Millisecond
)

type authRequest struct {
	PassCode string `json:"passCode"`
}

type authResponse struct {
	OK    bool   `json:"ok"`
	Token string `json:"token,omitempty"`
}

// handleAuth 是唯一会见到原始口令的接口：验过之后签发一条无状态会话，之后只认会话。
func (s *server) handleAuth(w http.ResponseWriter, r *http.Request) {
	started := time.Now()

	passCode, failed := s.readPassCode(r)
	if failed != nil {
		s.finishAuth(started, r, false)
		s.fail(w, r, *failed)

		return
	}

	matched, err := s.opts.App.Authenticate(r.Context(), passCode)
	if errors.Is(err, app.ErrLetterUnavailable) {
		s.finishAuth(started, r, false)
		s.fail(w, r, failLetterUnavailable)

		return
	}
	if err != nil {
		s.finishAuth(started, r, false)
		s.logger().Error("authenticate failed", "error", err)
		s.fail(w, r, failInternal)

		return
	}

	if !matched {
		s.finishAuth(started, r, false)
		w.Header().Set("WWW-Authenticate", "Bearer")
		s.fail(w, r, failPassCodeInvalid)

		return
	}

	token, err := s.opts.SessionSigner.Issue(s.opts.App.SessionBinding())
	s.finishAuth(started, r, true)
	if err != nil {
		s.logger().Error("issue session", "error", err)
		s.fail(w, r, failInternal)

		return
	}

	httpx.SetLanguageHeaders(w, s.language(r))
	httpx.WriteJSON(w, s.logger(), http.StatusOK, authResponse{OK: true, Token: token})
}

// readPassCode 只从 JSON 请求体里取口令：格式、空值、超长都能从请求本身判定。
func (s *server) readPassCode(r *http.Request) (string, *failure) {
	var request authRequest

	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&request); err != nil {
		f := failRequestInvalid

		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			f = failRequestTooLarge
		}

		return "", &f
	}

	// 只接受一个 JSON 值：尾随数据（含超过上限的填充）一律拒绝，让请求体上限名副其实。
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		f := failRequestInvalid

		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			f = failRequestTooLarge
		}

		return "", &f
	}

	passCode := strings.TrimSpace(request.PassCode)
	if passCode == "" || len(passCode) > maxPassCodeLength {
		f := failRequestInvalid

		return "", &f
	}

	return passCode, nil
}

// finishAuth 把认证步骤补足到「下限 + 随机抖动」，成功与失败走同一条路；审计日志只记结果。
func (s *server) finishAuth(started time.Time, r *http.Request, ok bool) {
	// 下限为 0 是测试配置：此时既不等待也不抖动，免得测试白等。
	if s.opts.AuthFloor > 0 {
		if wait := s.opts.AuthFloor + rand.N(authFloorJitter) - time.Since(started); wait > 0 {
			time.Sleep(wait)
		}
	}

	s.logger().Info("login", "client_ip", s.clientIP(r), "ok", ok)
}

// requireAuth 包住需要会话的接口：会话只从 Authorization: Bearer 取。
func (s *server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		binding := s.opts.App.SessionBinding()
		token, ok := bearerToken(r)
		if binding == "" || !ok || !s.opts.SessionSigner.Valid(token, binding) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			s.fail(w, r, failUnauthorized)

			return
		}

		next(w, r)
	}
}

// bearerToken 取出 Authorization 头里 Bearer 后面的值；格式不对或为空都算「没带」。
func bearerToken(r *http.Request) (string, bool) {
	scheme, value, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	token := strings.TrimSpace(value)

	return token, token != ""
}
