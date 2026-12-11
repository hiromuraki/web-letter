package core

import "testing"

func TestHashAndVerifySecret(t *testing.T) {
	encoded, err := HashSecret("secret")
	if err != nil {
		t.Fatalf("hash secret: %v", err)
	}

	matched, err := VerifySecret("secret", encoded)
	if err != nil || !matched {
		t.Fatalf("verify correct secret: matched = %v, err = %v", matched, err)
	}

	matched, err = VerifySecret("secret2", encoded)
	if err != nil {
		t.Fatalf("verify wrong secret: %v", err)
	}
	if matched {
		t.Fatal("wrong secret matched")
	}
}

func TestVerifySecretRejectsMalformedHash(t *testing.T) {
	if _, err := VerifySecret("secret", "not-a-phc-string"); err == nil {
		t.Fatal("expected an error for a malformed hash")
	}
}
