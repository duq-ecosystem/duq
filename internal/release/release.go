// Package release tells the programs the project released from any other. The pipeline signs each program of an image it
// publishes with a key that no installation holds, and what replaces a program asks here first.
package release

import (
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
)

// The programs the pipeline signs.
const (
	Core = "duq"
	Node = "duq-node"
)

// SignatureSuffix is what the name of a program's signature adds to the name of the program it lies beside.
const SignatureSuffix = ".sig"

// Key returns the public half of the key the pipeline signs with.
func Key() ed25519.PublicKey {
	return ed25519.PublicKey{
		0x63, 0x6a, 0x0c, 0x6e, 0xe3, 0x76, 0x95, 0x74,
		0xf4, 0xdf, 0xfd, 0x71, 0xc4, 0x1c, 0xe6, 0xb1,
		0x63, 0x03, 0x81, 0x73, 0xe4, 0xe0, 0x6b, 0x40,
		0xe1, 0x75, 0x26, 0xf9, 0xde, 0x5a, 0xc1, 0x46,
	}
}

// Statement returns what the signature of the program name, built from the commit revision with the content data, is
// made over. The step Sign of the pipeline writes the same text.
func Statement(name, revision string, data []byte) []byte {
	return fmt.Appendf(nil, "duq release\nprogram %s\nrevision %s\nsha256 %x\n", name, revision, sha256.Sum256(data))
}

// Verify returns nil when signature is that of the program name, built from the commit revision with the content data,
// by the holder of key.
func Verify(key ed25519.PublicKey, name, revision string, data, signature []byte) error {
	if !ed25519.Verify(key, Statement(name, revision, data), signature) {
		return fmt.Errorf("%s of %q is not signed by the project's release key", name, revision)
	}
	return nil
}
