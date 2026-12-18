package nodes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"strings"

	"github.com/duq-ecosystem/duq/internal/bus"
)

// keySize is the length of a node's key in bytes; the key is written as twice as many hexadecimal digits.
const keySize = 32

var nodeName = regexp.MustCompile(bus.NodeNamePattern)

var (
	errKeyForm = errors.New("the node's key is not 64 hexadecimal digits")
	errName    = errors.New("invalid node name")
)

// Writer replaces the value kept under a name.
type Writer interface {
	Put(ctx context.Context, name, value string) error
}

// Keep reads the key of the node name from r to its end, cuts one trailing line break, and puts the SHA-256 of the
// key, as hexadecimal digits, under node/<name>.
func Keep(ctx context.Context, w Writer, name string, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if !nodeName.MatchString(name) {
		return errName
	}
	key := strings.TrimSuffix(string(data), "\n")
	if raw, err := hex.DecodeString(key); err != nil || len(raw) != keySize {
		return errKeyForm
	}
	return w.Put(ctx, secretName(name), hash(key))
}

// secretName is the name under which the hash of the key of the node name is kept.
func secretName(name string) string {
	return "node/" + name
}

// hash is the SHA-256 of key as hexadecimal digits.
func hash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}
