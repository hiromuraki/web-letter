package i18n

import "testing"

func TestNegotiate(t *testing.T) {
	cases := []struct {
		header string
		want   Language
	}{
		{"", Chinese},
		{"en-US,en;q=0.9", English},
		{"zh-CN,zh;q=0.9,en;q=0.8", Chinese},
		{"fr-FR,en;q=0.9", English},
		{"*", Chinese},
	}

	for _, item := range cases {
		if got := Negotiate(item.header); got != item.want {
			t.Fatalf("Negotiate(%q) = %q, want %q", item.header, got, item.want)
		}
	}
}

func TestTranslate(t *testing.T) {
	if got := T(English, "auth.passcode-invalid"); got != "Invalid passcode" {
		t.Fatalf("T = %q", got)
	}
	if got := T(Chinese, "missing.key"); got != "missing.key" {
		t.Fatalf("unknown key = %q, want the key itself", got)
	}
}
