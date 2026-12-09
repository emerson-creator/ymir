package secrets

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"
)

func newTestBox(t *testing.T) *Box {
	t.Helper()
	key := make([]byte, 32)
	rand.Read(key)
	b, err := NewBox(key)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRoundTrip(t *testing.T) {
	b := newTestBox(t)
	ct, err := b.Encrypt([]byte("s3cret"), []byte("app/DB_PASSWORD"))
	if err != nil {
		t.Fatal(err)
	}
	pt, err := b.Decrypt(ct, []byte("app/DB_PASSWORD"))
	if err != nil {
		t.Fatal(err)
	}
	if string(pt) != "s3cret" {
		t.Fatalf("got %q", pt)
	}
}

func TestSamePlaintextGivesDifferentCiphertext(t *testing.T) {
	b := newTestBox(t)
	a, _ := b.Encrypt([]byte("same"), nil)
	c, _ := b.Encrypt([]byte("same"), nil)
	if bytes.Equal(a, c) {
		t.Fatal("random nonce must make every ciphertext unique")
	}
}

func TestDecryptFailures(t *testing.T) {
	b := newTestBox(t)
	aad := []byte("app/KEY")
	ct, _ := b.Encrypt([]byte("value"), aad)

	tampered := bytes.Clone(ct)
	tampered[len(tampered)-1] ^= 0xFF

	tests := map[string]struct {
		box  *Box
		data []byte
		aad  []byte
	}{
		"tampered ciphertext":     {b, tampered, aad},
		"wrong aad (swapped row)": {b, ct, []byte("other-app/KEY")},
		"wrong key":               {newTestBox(t), ct, aad},
		"truncated":               {b, ct[:5], aad},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := tt.box.Decrypt(tt.data, tt.aad); !errors.Is(err, ErrDecrypt) {
				t.Fatalf("expected ErrDecrypt, got %v", err)
			}
		})
	}
}

func TestKeyLength(t *testing.T) {
	if _, err := NewBox(make([]byte, 16)); err == nil {
		t.Fatal("expected error for a 16-byte key")
	}
}