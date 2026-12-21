package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
)

// nodeCommand declares the flag --name of the command node.
func (p program) nodeCommand(flags *flag.FlagSet) func(context.Context) error {
	name := flags.String("name", "", "the name of the node whose key the standard input holds")
	return func(ctx context.Context) error { return interrupted(ctx, p.keepNodeKey(ctx, *name)) }
}

// nodeName is the node name pattern.
var nodeName = regexp.MustCompile(nodes.NamePattern)

// errInvalidNodeName is the error of a name outside the node name pattern.
var errInvalidNodeName = errors.New("invalid node name")

// errNodeKeyForm is the error of a node's key that is not nodes.KeyDigits hexadecimal digits.
var errNodeKeyForm = fmt.Errorf("the node's key is not %d hexadecimal digits", nodes.KeyDigits)

// keepNodeKey refuses a name outside the node name pattern, reads the key of the node name from the standard input
// to its end, cuts one trailing line break, refuses a key that is not nodes.KeyDigits hexadecimal digits, and keeps the SHA-256 of
// the key under node/<name> in the store of secrets.
func (p program) keepNodeKey(ctx context.Context, name string) error {
	if !nodeName.MatchString(name) {
		return errInvalidNodeName
	}
	input, err := io.ReadAll(p.in)
	if err != nil {
		return err
	}
	key := strings.TrimSuffix(string(input), "\n")
	if _, err := hex.DecodeString(key); len(key) != nodes.KeyDigits || err != nil {
		return errNodeKeyForm
	}
	db, store, err := p.openStore(ctx)
	if err != nil {
		return err
	}
	defer db.close()
	return store.Put(ctx, link.SecretName(name), link.Hash(key))
}
