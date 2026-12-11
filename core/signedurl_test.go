package core

import (
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"
)

var signedURLTestKey = []byte("0123456789abcdef0123456789abcdef")

func TestSignedURLRoundTrip(t *testing.T) {
	signer := NewURLSigner(signedURLTestKey, time.Minute)
	now := time.Now()

	signature, expires := signer.Sign(http.MethodGet, "/files/avatar.jpg", now)
	rawExpires := strconv.FormatInt(expires, 10)

	if err := signer.Validate(http.MethodGet, "/files/avatar.jpg", signature, rawExpires, now); err != nil {
		t.Fatalf("validate signed url: %v", err)
	}
	if err := signer.Validate(http.MethodPost, "/files/avatar.jpg", signature, rawExpires, now); !errors.Is(err, ErrURLSignature) {
		t.Fatalf("method change: err = %v", err)
	}
	if err := signer.Validate(http.MethodGet, "/files/music.mp3", signature, rawExpires, now); !errors.Is(err, ErrURLSignature) {
		t.Fatalf("path change: err = %v", err)
	}
	if err := signer.Validate(http.MethodGet, "/files/avatar.jpg", signature+"x", rawExpires, now); !errors.Is(err, ErrURLSignature) {
		t.Fatalf("signature change: err = %v", err)
	}
}

func TestSignedURLExpiry(t *testing.T) {
	signer := NewURLSigner(signedURLTestKey, time.Minute)
	now := time.Now()

	signature, expires := signer.Sign(http.MethodGet, "/files/avatar.jpg", now.Add(-2*time.Minute))
	rawExpires := strconv.FormatInt(expires, 10)

	if err := signer.Validate(http.MethodGet, "/files/avatar.jpg", signature, rawExpires, now); !errors.Is(err, ErrURLExpired) {
		t.Fatalf("expired url: err = %v", err)
	}
}
