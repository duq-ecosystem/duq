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

// Sealer seals and opens the values of the store with XChaCha20-Poly1305 under the store's key. The additional data of
// a sealing is the name of its row.
type Sealer struct {
	aead     cipher.AEAD
	variable string
}

// KeySize is the number of bytes of the key the store seals its secrets under, given in twice as many hexadecimal
// digits: the key size of XChaCha20-Poly1305.
const KeySize = chacha20poly1305.KeySize

// errKeyForm is the error of a key that is not 2*KeySize hexadecimal digits.
var errKeyForm = fmt.Errorf("the key is not %d hexadecimal digits", 2*KeySize)

var errTooShort = errors.New("the sealed value is shorter than its nonce")

// NewSealer returns the sealer of the key given as 2*KeySize hexadecimal digits, whose errors name the
// variable the key was read from.
func NewSealer(variable, key string) (*Sealer, error) {
	raw, err := hex.DecodeString(key)
	if err != nil || len(raw) != KeySize {
		return nil, fmt.Errorf("%s: %w", variable, errKeyForm)
	}
	aead, err := chacha20poly1305.NewX(raw)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead, variable: variable}, nil
}

// Seal returns a fresh random nonce followed by the value sealed under name.
func (s *Sealer) Seal(name, value string) []byte {
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(value)+s.aead.Overhead())
	_, _ = rand.Read(nonce) // crypto/rand.Read never returns an error.
	return s.aead.Seal(nonce, nonce, []byte(value), []byte(name))
}

// Reseal returns the value that sealed holds under the name from, sealed under the name to: a sealing opens under the
// name it was made for alone, so a secret is renamed only by sealing it again.
func (s *Sealer) Reseal(from, to string, sealed []byte) ([]byte, error) {
	value, err := s.Open(from, sealed)
	if err != nil {
		return nil, err
	}
	return s.Seal(to, value), nil
}

// Open returns the value that sealed holds under name.
func (s *Sealer) Open(name string, sealed []byte) (string, error) {
	if len(sealed) < s.aead.NonceSize() {
		return "", fmt.Errorf("the secret %s does not open with %s: %w", name, s.variable, errTooShort)
	}
	nonce, ciphertext := sealed[:s.aead.NonceSize()], sealed[s.aead.NonceSize():]
	value, err := s.aead.Open(nil, nonce, ciphertext, []byte(name))
	if err != nil {
		return "", fmt.Errorf("the secret %s does not open with %s: %w", name, s.variable, err)
	}
	return string(value), nil
}
