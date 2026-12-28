// Package nest is the port of the server's own host daemon: what the core asks of the machine Duq runs on.
package nest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// KeyDigits is the number of hexadecimal digits of a nest key: 32 random bytes.
const KeyDigits = 64

// ErrNotConnected is the error of an action on the nest when it is not connected to the core.
var ErrNotConnected = errors.New("the nest is not connected")

// RemoteError is the error the nest returned from the host.
type RemoteError struct {
	Cause string
}

func (e *RemoteError) Error() string { return "nest: " + e.Cause }

// Key is the secret key a nest daemon presents to the core: 64 lowercase hexadecimal digits.
type Key struct {
	text string
}

// ParseKey checks that text is 64 lowercase hexadecimal digits and returns it as a Key.
func ParseKey(text string) (Key, error) {
	if len(text) != KeyDigits {
		return Key{}, fmt.Errorf("the nest's key is not %d hexadecimal digits", KeyDigits)
	}
	for i := range len(text) {
		c := text[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return Key{}, fmt.Errorf("the nest's key is not %d hexadecimal digits", KeyDigits)
		}
	}
	return Key{text: text}, nil
}

// String returns the key's hexadecimal text.
func (k Key) String() string { return k.text }

// Hash returns the SHA-256 hex digest of k, what the store of secrets keeps.
func (k Key) Hash() string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(k.text)))
	return hex.EncodeToString(sum[:])
}

// ExecRequest describes a bounded shell command asked of the server's host daemon.
type ExecRequest struct {
	RequestID      string
	Command        string
	Workdir        string
	TimeoutSeconds int32
	Background     bool
}

// ExecResult reports the exit code and bounded stdout/stderr from a host shell command.
type ExecResult struct {
	ExitCode  int32
	Stdout    string
	Stderr    string
	Truncated bool
}

// Nest is what the core asks of the server's host daemon.
type Nest interface {
	// Version asks the connected nest for its build revision under requestID.
	Version(ctx context.Context, requestID string) (string, error)
	// SwitchEngine asks the connected nest to switch the server's engine under requestID.
	SwitchEngine(ctx context.Context, requestID, engine string) error
	// ExecCommand asks the connected nest to run a bounded shell command on the server host.
	ExecCommand(ctx context.Context, req ExecRequest) (ExecResult, error)
}
