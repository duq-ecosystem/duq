// Package nodes is the port through which the core asks a node, on the server or on another device.
package nodes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
)

// NamePattern is the pattern of a node name.
const NamePattern = `^[a-z0-9]+(-[a-z0-9]+)*$`

var namePattern = regexp.MustCompile(NamePattern)

// ErrInvalidName is the error of a name outside the node name pattern.
var ErrInvalidName = errors.New("invalid node name")

// ValidName reports whether name is the name of a node.
func ValidName(name string) bool { return namePattern.MatchString(name) }

// KeyDigits is the number of hexadecimal digits of a node's key.
const KeyDigits = 64

// ValidKey reports whether key has the form of a node's key: KeyDigits hexadecimal digits.
func ValidKey(key string) bool {
	_, err := hex.DecodeString(key)
	return len(key) == KeyDigits && err == nil
}

// NameHeader is the metadata key of the name a node opens its tunnel with.
const NameHeader = "duq-node-name"

// KeyHeader is the metadata key of the key a node opens its tunnel with, given after KeyScheme.
const KeyHeader = "authorization"

// KeyScheme is the prefix of a node's key in KeyHeader.
const KeyScheme = "Bearer "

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
