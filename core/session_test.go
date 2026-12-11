package core

import (
	"testing"
	"time"
)

var sessionTestKey = []byte("0123456789abcdef0123456789abcdef")

func TestSessionRoundTrip(t *testing.T) {
	signer := NewSessionSigner(sessionTestKey, time.Hour)
	binding := signer.Binding("OPEN")

	token, err := signer.Issue(binding)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	if !NewSessionSigner(sessionTestKey, time.Hour).Valid(token, signer.Binding("OPEN")) {
		t.Fatal("fresh session did not validate")
	}
}

func TestSessionRejectsOtherBinding(t *testing.T) {
	signer := NewSessionSigner(sessionTestKey, time.Hour)

	token, err := signer.Issue(signer.Binding("OPEN"))
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}

	if signer.Valid(token, signer.Binding("CHANGED")) {
		t.Fatal("session survived a passcode change")
	}
	if signer.Valid(token, "") {
		t.Fatal("session validated without a binding")
	}
}

func TestSessionRejectsTamperedToken(t *testing.T) {
	signer := NewSessionSigner(sessionTestKey, time.Hour)
	binding := signer.Binding("OPEN")

	token, err := signer.Issue(binding)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}

	replacement := byte('A')
	if token[len(token)-1] == replacement {
		replacement = 'B'
	}
	tampered := token[:len(token)-1] + string(replacement)

	if signer.Valid(tampered, binding) {
		t.Fatal("tampered session validated")
	}
	if signer.Valid("not-a-token", binding) {
		t.Fatal("malformed session validated")
	}
}

func TestSessionRejectsExpiredToken(t *testing.T) {
	signer := NewSessionSigner(sessionTestKey, -time.Second)
	binding := signer.Binding("OPEN")

	token, err := signer.Issue(binding)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	if NewSessionSigner(sessionTestKey, time.Hour).Valid(token, binding) {
		t.Fatal("expired session validated")
	}
}
