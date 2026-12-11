package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

// signedURLVersion 是签名串的版本域，换格式就换它。
const signedURLVersion = "v1"

var (
	ErrURLSignature = errors.New("signed url signature mismatch")
	ErrURLExpired   = errors.New("signed url expired")
)

// URLSigner 给资源路径签短时链接：签名覆盖方法、路径与过期时间。
type URLSigner struct {
	key []byte
	ttl time.Duration
}

func NewURLSigner(key []byte, ttl time.Duration) *URLSigner {
	return &URLSigner{key: key, ttl: ttl}
}

// Sign 返回签名与过期时间戳；path 必须是 URL 里实际出现的转义形式。
func (s *URLSigner) Sign(method, path string, now time.Time) (string, int64) {
	expires := now.Add(s.ttl).Unix()

	return s.signature(method, path, expires), expires
}

// Validate 先验签、再判断过期：签名不对与过期给不同错误，调用方据此定错误码。
func (s *URLSigner) Validate(method, path, signature, rawExpires string, now time.Time) error {
	expires, err := strconv.ParseInt(rawExpires, 10, 64)
	if err != nil {
		return ErrURLSignature
	}

	expected := s.signature(method, path, expires)
	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return ErrURLSignature
	}

	if now.Unix() > expires {
		return ErrURLExpired
	}

	return nil
}

func (s *URLSigner) signature(method, path string, expires int64) string {
	body := strings.Join([]string{
		signedURLVersion,
		method,
		path,
		strconv.FormatInt(expires, 10),
	}, "|")

	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(body))

	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
