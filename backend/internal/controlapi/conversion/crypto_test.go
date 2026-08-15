package conversion

import (
	"bytes"
	"testing"
)

func TestSecretEnvelopeRoundTrip(t *testing.T) {
	t.Setenv("FLOWX_DATA_KEY", "unit-test-independent-key")
	plain := []byte("0123456789abcdef0123456789abcdef")
	sealed, err := sealSecret(plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(sealed, plain) {
		t.Fatal("secret stored in plaintext")
	}
	opened, err := openSecret(sealed)
	if err != nil || !bytes.Equal(opened, plain) {
		t.Fatalf("round trip failed: %v", err)
	}
}
