package core

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// sessionVersion 是签名串的版本域：换格式就换它，老 token 自然全部失效。
const sessionVersion = "v1"

// sessionNonceLen 是每条 token 的随机部分：16 字节足够唯一，token 也不会太长。
const sessionNonceLen = 16

// sessionEncoding 用 Strict 变体：非规范 base64 能让同一段字节有多种写法。
var sessionEncoding = base64.RawURLEncoding.Strict()

// SessionSigner 签发与校验无状态会话：
//
//	<base64url(exp|nonce)>.<base64url(HMAC-SHA256(key, "v1|" + 口令绑定值 + "|" + 前面那串))>
//
// 签名里带一份口令绑定值，所以换口令等于让已签发的会话全部失效；服务端仍然不存会话。
type SessionSigner struct {
	key []byte
	ttl time.Duration
}

func NewSessionSigner(key []byte, ttl time.Duration) *SessionSigner {
	return &SessionSigner{key: key, ttl: ttl}
}

// Binding 把口令映射成会话绑定值。用 HMAC 而不是明文摘要：token 泄露后无法据此离线穷举口令。
func (s *SessionSigner) Binding(secret string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte("binding|" + secret))

	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Issue 签一条会话，过期时间是「现在 + TTL」，秒级时间戳。
func (s *SessionSigner) Issue(binding string) (string, error) {
	nonce := make([]byte, sessionNonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}

	plain := strconv.FormatInt(time.Now().Add(s.ttl).Unix(), 10) + "|" + base64.RawURLEncoding.EncodeToString(nonce)
	payload := base64.RawURLEncoding.EncodeToString([]byte(plain))

	return payload + "." + base64.RawURLEncoding.EncodeToString(s.sign(binding, payload)), nil
}

// Valid 先验签、再看过期：形状不对、绑定值不对、过期了都只回 false。
func (s *SessionSigner) Valid(token, binding string) bool {
	payload, encoded, found := strings.Cut(token, ".")
	if !found || payload == "" || encoded == "" || strings.Contains(encoded, ".") {
		return false
	}

	signature, err := sessionEncoding.DecodeString(encoded)
	if err != nil || subtle.ConstantTimeCompare(signature, s.sign(binding, payload)) != 1 {
		return false
	}

	plain, err := sessionEncoding.DecodeString(payload)
	if err != nil {
		return false
	}

	rawExpires, rawNonce, found := strings.Cut(string(plain), "|")
	if !found {
		return false
	}

	expires, err := strconv.ParseInt(rawExpires, 10, 64)
	if err != nil {
		return false
	}

	nonce, err := sessionEncoding.DecodeString(rawNonce)
	if err != nil || len(nonce) != sessionNonceLen {
		return false
	}

	return time.Now().Before(time.Unix(expires, 0))
}

// sign 签的是 token 里那段原文与绑定值，不是解码后的字段，避免「解析再拼回去」的歧义。
func (s *SessionSigner) sign(binding, payload string) []byte {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(sessionVersion + "|" + binding + "|" + payload))

	return mac.Sum(nil)
}
