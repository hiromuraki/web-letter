package api_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"web-letter/internal/testenv"
)

func decodeError(t *testing.T, payload []byte) (code, detail string) {
	t.Helper()

	var body struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		t.Fatalf("decode error body %q: %v", payload, err)
	}

	return body.Code, body.Detail
}

func TestProbes(t *testing.T) {
	env := testenv.New(t)

	response, payload := env.Request(t, http.MethodGet, "/livez", "", "")
	if response.StatusCode != http.StatusOK || !strings.Contains(string(payload), "ok") {
		t.Fatalf("livez = %d %s", response.StatusCode, payload)
	}

	response, payload = env.Request(t, http.MethodGet, "/readyz", "", "")
	if response.StatusCode != http.StatusOK || !strings.Contains(string(payload), "ready") {
		t.Fatalf("readyz = %d %s", response.StatusCode, payload)
	}
}

func TestAuthFlow(t *testing.T) {
	env := testenv.New(t)

	response, payload := env.Request(t, http.MethodPost, "/api/auth", `{"passCode":"wrong"}`, "")
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong passcode status = %d, body = %s", response.StatusCode, payload)
	}
	if response.Header.Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("wrong passcode challenge = %q", response.Header.Get("WWW-Authenticate"))
	}
	if code, _ := decodeError(t, payload); code != "AUTH_PASSCODE_INVALID" {
		t.Fatalf("wrong passcode code = %q", code)
	}

	token := env.Token(t)

	response, payload = env.Request(t, http.MethodGet, "/api/letter", "", "")
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("letter without session = %d, body = %s", response.StatusCode, payload)
	}

	response, payload = env.Request(t, http.MethodGet, "/api/letter", "", "garbage")
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("letter with bad session = %d, body = %s", response.StatusCode, payload)
	}

	response, payload = env.Request(t, http.MethodGet, "/api/letter", "", token)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("letter status = %d, body = %s", response.StatusCode, payload)
	}

	var letter struct {
		Title   string `json:"title"`
		Avatar  string `json:"avatar"`
		Content string `json:"content"`
		Sign    string `json:"sign"`
		Music   string `json:"music"`
	}
	if err := json.Unmarshal(payload, &letter); err != nil {
		t.Fatalf("decode letter: %v", err)
	}
	if letter.Title != "测试信件" || letter.Content != "第一段。\n第二段。" || letter.Sign != "署名" {
		t.Fatalf("unexpected letter: %+v", letter)
	}
	if !strings.HasPrefix(letter.Avatar, "/files/avatar.txt?sig=") || !strings.Contains(letter.Avatar, "&exp=") {
		t.Fatalf("avatar is not a signed url: %q", letter.Avatar)
	}
	if strings.Contains(string(payload), "passCode") {
		t.Fatal("letter response leaks the passcode field")
	}

	response, payload = env.Request(t, http.MethodGet, letter.Avatar, "", "")
	if response.StatusCode != http.StatusOK || string(payload) != "avatar-bytes" {
		t.Fatalf("fetch avatar = %d %q", response.StatusCode, payload)
	}

	response, payload = env.Request(t, http.MethodGet, letter.Music, "", "")
	if response.StatusCode != http.StatusOK || string(payload) != "music-bytes" {
		t.Fatalf("fetch music = %d %q", response.StatusCode, payload)
	}
}

func TestPasscodeChangeRevokesSession(t *testing.T) {
	env := testenv.New(t)
	token := env.Token(t)

	env.WriteLetter(t, "TITLE:改过的信\nSIGN:署名\nPASSCODE:NEWCODE9\n\n正文\n")

	response, payload := env.Request(t, http.MethodGet, "/api/letter", "", token)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session after passcode change = %d, payload = %s", response.StatusCode, payload)
	}

	response, payload = env.Request(t, http.MethodPost, "/api/auth", `{"passCode":"NEWCODE9"}`, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("new passcode status = %d, payload = %s", response.StatusCode, payload)
	}
}

func TestAuthRejectsMalformedBody(t *testing.T) {
	env := testenv.New(t)

	cases := []string{`{"passCode":`, `{"passCode":""}`, `{}`}

	for _, body := range cases {
		response, payload := env.Request(t, http.MethodPost, "/api/auth", body, "")
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("body %s: status = %d, payload = %s", body, response.StatusCode, payload)
		}
		if code, _ := decodeError(t, payload); code != "REQUEST_INVALID" {
			t.Fatalf("body %s: code = %q", body, code)
		}
	}
}

func TestAuthRejectsTrailingData(t *testing.T) {
	env := testenv.New(t)

	response, payload := env.Request(t, http.MethodPost, "/api/auth", `{"passCode":"OPEN123"} {}`, "")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("trailing json status = %d, payload = %s", response.StatusCode, payload)
	}

	// 合法 JSON 之后跟一段超长填充：请求体上限必须照样生效。
	padded := `{"passCode":"OPEN123"}` + strings.Repeat(" ", 8192)
	response, payload = env.Request(t, http.MethodPost, "/api/auth", padded, "")
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("trailing padding status = %d, payload = %s", response.StatusCode, payload)
	}
}

func TestAuthBodyTooLarge(t *testing.T) {
	env := testenv.New(t)

	body := `{"passCode":"` + strings.Repeat("a", 8192) + `"}`

	response, payload := env.Request(t, http.MethodPost, "/api/auth", body, "")
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("large body status = %d, payload = %s", response.StatusCode, payload)
	}
	if code, _ := decodeError(t, payload); code != "REQUEST_TOO_LARGE" {
		t.Fatalf("large body code = %q", code)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	env := testenv.New(t)

	response, payload := env.Request(t, http.MethodGet, "/api/auth", "", "")
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/auth = %d, payload = %s", response.StatusCode, payload)
	}
	if allow := response.Header.Get("Allow"); allow != "POST" {
		t.Fatalf("Allow for /api/auth = %q", allow)
	}

	response, payload = env.Request(t, http.MethodPost, "/api/letter", `{}`, "")
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/letter = %d, payload = %s", response.StatusCode, payload)
	}
	if allow := response.Header.Get("Allow"); allow != "GET, HEAD" {
		t.Fatalf("Allow for /api/letter = %q", allow)
	}
}

func TestUnknownAPIPath(t *testing.T) {
	env := testenv.New(t)

	response, payload := env.Request(t, http.MethodGet, "/api/unknown", "", "")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown api = %d, payload = %s", response.StatusCode, payload)
	}
	if code, _ := decodeError(t, payload); code != "NOT_FOUND" {
		t.Fatalf("unknown api code = %q", code)
	}
}

func TestStaticFilesAndSPAFallback(t *testing.T) {
	env := testenv.New(t)

	response, payload := env.Request(t, http.MethodGet, "/", "", "")
	if response.StatusCode != http.StatusOK || !strings.Contains(string(payload), "<!doctype html>") {
		t.Fatalf("index = %d %q", response.StatusCode, payload)
	}

	response, payload = env.Request(t, http.MethodGet, "/assets/app.js", "", "")
	if response.StatusCode != http.StatusOK || !strings.Contains(response.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("asset = %d, cache = %q, payload = %q", response.StatusCode, response.Header.Get("Cache-Control"), payload)
	}

	response, payload = env.Request(t, http.MethodGet, "/navigation", "", "")
	if response.StatusCode != http.StatusOK || !strings.Contains(string(payload), "<!doctype html>") {
		t.Fatalf("spa fallback = %d %q", response.StatusCode, payload)
	}

	response, payload = env.Request(t, http.MethodGet, "/missing.txt", "", "")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing asset = %d, payload = %s", response.StatusCode, payload)
	}
}

func TestAssetLinksRequireSignature(t *testing.T) {
	env := testenv.New(t)

	response, payload := env.Request(t, http.MethodGet, "/files/avatar.txt", "", "")
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("unsigned asset = %d, payload = %s", response.StatusCode, payload)
	}

	validSignature, validExpires := env.URLSigner.Sign(http.MethodGet, "/files/avatar.txt", time.Now())
	path := "/files/avatar.txt?sig=" + validSignature + "&exp=" + strconv.FormatInt(validExpires, 10)

	response, payload = env.Request(t, http.MethodGet, path, "", "")
	if response.StatusCode != http.StatusOK || string(payload) != "avatar-bytes" {
		t.Fatalf("signed asset = %d %q", response.StatusCode, payload)
	}

	tampered := tamperSignature(validSignature)
	path = "/files/avatar.txt?sig=" + tampered + "&exp=" + strconv.FormatInt(validExpires, 10)
	response, payload = env.Request(t, http.MethodGet, path, "", "")
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("tampered asset = %d, payload = %s", response.StatusCode, payload)
	}
	if code, _ := decodeError(t, payload); code != "FILES_SIGNATURE_INVALID" {
		t.Fatalf("tampered asset code = %q", code)
	}

	expiredSignature, expiredAt := env.URLSigner.Sign(http.MethodGet, "/files/avatar.txt", time.Now().Add(-time.Hour))
	path = "/files/avatar.txt?sig=" + expiredSignature + "&exp=" + strconv.FormatInt(expiredAt, 10)
	response, payload = env.Request(t, http.MethodGet, path, "", "")
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("expired asset = %d, payload = %s", response.StatusCode, payload)
	}
	if code, _ := decodeError(t, payload); code != "FILES_URL_EXPIRED" {
		t.Fatalf("expired asset code = %q", code)
	}
}

func TestAssetPathRejectsBackslashEscapes(t *testing.T) {
	env := testenv.New(t)

	// 签名覆盖的是转义后的路径；Windows 上 filepath 会把反斜杠当分隔符，
	// 所以这类路径即便签名正确也必须按「文件不存在」处理，不能落到 DATA_DIR 之外。
	for _, encoded := range []string{"/files/..%5Cletter", "/files/a%5C..%5C..%5Cletter"} {
		signature, expires := env.URLSigner.Sign(http.MethodGet, encoded, time.Now())
		path := encoded + "?sig=" + signature + "&exp=" + strconv.FormatInt(expires, 10)

		response, payload := env.Request(t, http.MethodGet, path, "", "")
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("path %q = %d, payload = %s", encoded, response.StatusCode, payload)
		}
	}
}

func TestLanguageNegotiation(t *testing.T) {
	env := testenv.New(t)

	request, err := http.NewRequest(http.MethodPost, env.Server.URL+"/api/auth", strings.NewReader(`{"passCode":"wrong"}`))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")

	response, payload := env.Do(t, request)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, payload = %s", response.StatusCode, payload)
	}
	if lang := response.Header.Get("Content-Language"); lang != "en-us" {
		t.Fatalf("Content-Language = %q", lang)
	}
	if vary := response.Header.Get("Vary"); !strings.Contains(vary, "Accept-Language") {
		t.Fatalf("Vary = %q", vary)
	}
	if code, detail := decodeError(t, payload); code != "AUTH_PASSCODE_INVALID" || detail != "Invalid passcode" {
		t.Fatalf("english error = %q %q", code, detail)
	}
}

func tamperSignature(signature string) string {
	replacement := byte('A')
	if signature[len(signature)-1] == replacement {
		replacement = 'B'
	}

	return signature[:len(signature)-1] + string(replacement)
}
