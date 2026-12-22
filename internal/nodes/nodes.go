// Package nodes is the port through which the core asks a node, on the server or on another device.
package nodes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
)

// NamePattern is the pattern of a node name.
const NamePattern = `^[a-z0-9]+(-[a-z0-9]+)*$`

var namePattern = regexp.MustCompile(NamePattern)

// ErrInvalidName is the error of a name outside the node name pattern.
var ErrInvalidName = errors.New("invalid node name")

// ValidName reports whether name is the name of a node.
func ValidName(name string) bool { return namePattern.MatchString(name) }

// Name is the name of a node. Only ParseName builds one.
type Name struct{ text string }

// ParseName returns the name text, or ErrInvalidName for a text outside the node name pattern.
func ParseName(text string) (Name, error) {
	if !namePattern.MatchString(text) {
		return Name{}, ErrInvalidName
	}
	return Name{text: text}, nil
}

// UnmarshalText reads the name by ParseName.
func (n *Name) UnmarshalText(text []byte) error {
	name, err := ParseName(string(text))
	*n = name
	return err
}

// String returns the text of the name.
func (n Name) String() string { return n.text }

// KeyDigits is the number of hexadecimal digits of a node's key.
const KeyDigits = 64

// ErrInvalidKey is the error of a text that is not KeyDigits hexadecimal digits.
var ErrInvalidKey = fmt.Errorf("the node's key is not %d hexadecimal digits", KeyDigits)

// Key is a node's key: KeyDigits hexadecimal digits. Only ParseKey builds one.
type Key struct{ text string }

// ParseKey returns the key text, or ErrInvalidKey for a text that is not KeyDigits hexadecimal digits.
func ParseKey(text string) (Key, error) {
	if _, err := hex.DecodeString(text); len(text) != KeyDigits || err != nil {
		return Key{}, ErrInvalidKey
	}
	return Key{text: text}, nil
}

// UnmarshalText reads the key by ParseKey.
func (k *Key) UnmarshalText(text []byte) error {
	key, err := ParseKey(string(text))
	*k = key
	return err
}

// Text returns the text of the key.
func (k Key) Text() string { return k.text }

// Hash is what the store of secrets keeps of the key: the SHA-256 of its text, as lowercase hexadecimal digits.
func (k Key) Hash() string {
	sum := sha256.Sum256([]byte(k.text))
	return hex.EncodeToString(sum[:])
}

// ValidKey reports whether key has the form of a node's key: KeyDigits hexadecimal digits.
func ValidKey(key string) bool {
	_, err := hex.DecodeString(key)
	return len(key) == KeyDigits && err == nil
}

// KeyHash is what the store of secrets keeps of a node's key: the SHA-256 of its text, as lowercase hexadecimal
// digits.
func KeyHash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// ErrNotConnected is the error of a name with no connected node.
var ErrNotConnected = errors.New("node not connected")

// RemoteError is the error a node answered with, or the end of its stream while a request waited.
type RemoteError struct{ Cause string }

func (e *RemoteError) Error() string { return e.Cause }

// Info is what a node tells about itself.
type Info struct{ Name, Version string }

// Nodes is what the core asks of a node.
type Nodes interface {
	// Info asks the node name for its information under the request identifier requestID.
	Info(ctx context.Context, name, requestID string) (Info, error)
	// SwitchEngine asks the node name to switch the engine of its installation to engine under the request identifier
	// requestID; it returns nil when the node switched.
	SwitchEngine(ctx context.Context, name, requestID, engine string) error
}
