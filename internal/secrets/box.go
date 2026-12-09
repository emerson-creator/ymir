// Package secrets encrypts small values (like environment variables) at rest
// with AES-256-GCM.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

// version is the first byte of every ciphertext. If the format or key ever
// changes, old values can still be recognized and migrated.
const version byte = 1

// ErrDecrypt is returned for any decryption failure. It deliberately does not
// say why (wrong key, tampered data, wrong context) to avoid leaking details.
var ErrDecrypt = errors.New("secrets: decryption failed")

type Box struct {
	aead cipher.AEAD
}

// NewBox creates a Box from a 32-byte key (AES-256).
func NewBox(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("secrets: key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Encrypt returns version || nonce || ciphertext+tag.
//
// aad ("additional authenticated data") is not encrypted, but the ciphertext
// is bound to it: decrypting with a different aad fails. We use it to tie a
// value to its app and variable name, so values can't be swapped between rows.
func (b *Box) Encrypt(plaintext, aad []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("secrets: generate nonce: %w", err)
	}

	out := make([]byte, 0, 1+len(nonce)+len(plaintext)+b.aead.Overhead())
	out = append(out, version)
	out = append(out, nonce...)
	return b.aead.Seal(out, nonce, plaintext, aad), nil
}

// Decrypt reverses Encrypt. It fails if the data was modified, the key is
// wrong or aad differs from the one used to encrypt.
func (b *Box) Decrypt(data, aad []byte) ([]byte, error) {
	ns := b.aead.NonceSize()
	if len(data) < 1+ns+b.aead.Overhead() || data[0] != version {
		return nil, ErrDecrypt
	}
	nonce, ciphertext := data[1:1+ns], data[1+ns:]

	plaintext, err := b.aead.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}