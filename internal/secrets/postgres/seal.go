// Package postgres keeps the secrets of Duq sealed in the table secrets of Postgres.
package postgres

import (
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"golang.org/x/crypto/chacha20poly1305"
)

// Sealer seals and opens the values of the store with XChaCha20-Poly1305 under the key DUQ_STORE_KEY. The additional
// data of a sealing is the name of its row.
type Sealer struct {
	aead cipher.AEAD
}

// errKeyForm is the error of a key that is not 64 hexadecimal digits.
var errKeyForm = errors.New("DUQ_STORE_KEY is not 64 hexadecimal digits")

var errTooShort = errors.New("the sealed value is shorter than its nonce")

// NewSealer returns the sealer of the key given as 64 hexadecimal digits.
func NewSealer(key string) (*Sealer, error) {
	raw, err := hex.DecodeString(key)
	if err != nil || len(raw) != chacha20poly1305.KeySize {
		return nil, errKeyForm
	}
	aead, err := chacha20poly1305.NewX(raw)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

// Seal returns a fresh random nonce followed by the value sealed under name.
func (s *Sealer) Seal(name, value string) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(value)+s.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, []byte(value), []byte(name)), nil
}

// Open returns the value that sealed holds under name.
func (s *Sealer) Open(name string, sealed []byte) (string, error) {
	if len(sealed) < s.aead.NonceSize() {
		return "", fmt.Errorf("the secret %s does not open with DUQ_STORE_KEY: %w", name, errTooShort)
	}
	nonce, ciphertext := sealed[:s.aead.NonceSize()], sealed[s.aead.NonceSize():]
	value, err := s.aead.Open(nil, nonce, ciphertext, []byte(name))
	if err != nil {
		return "", fmt.Errorf("the secret %s does not open with DUQ_STORE_KEY: %w", name, err)
	}
	return string(value), nil
}
