package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/duq-ecosystem/duq/internal/nodes/link"
)

// nodeCommand declares the flag --name of the command node.
func (p program) nodeCommand(flags *flag.FlagSet) func(context.Context) error {
	name := flags.String("name", "", "the name of the node whose key the standard input holds")
	return func(ctx context.Context) error { return interrupted(ctx, p.keepNodeKey(ctx, *name)) }
}

// errNodeKeyForm is the error of a node's key that is not 64 hexadecimal digits.
var errNodeKeyForm = errors.New("the node's key is not 64 hexadecimal digits")

// keepNodeKey refuses a name outside the node name pattern, reads the key of the node name from the standard input
// to its end, cuts one trailing line break, refuses a key that is not 64 hexadecimal digits, and keeps the SHA-256 of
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
	if _, err := hex.DecodeString(key); len(key) != 64 || err != nil {
		return errNodeKeyForm
	}
	var cfg databaseConfig
	if err := parse(p.env, &cfg); err != nil {
		return err
	}
	sealer, err := p.sealer()
	if err != nil {
		return err
	}
	db, err := p.openDatabase(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.close()
	return db.secrets(sealer).Put(ctx, link.SecretName(name), link.Hash(key))
}
