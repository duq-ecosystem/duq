package main

import (
	"context"
	"flag"

	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/provision"
)

// nodeCommand declares the flag --name of the command node.
func (p program) nodeCommand(flags *flag.FlagSet) func(context.Context) error {
	name := flags.String(programs.NameFlag, "", "the name of the node whose key the standard input holds")
	return func(ctx context.Context) error { return interrupted(ctx, p.keepNodeKey(ctx, *name)) }
}

// keepNodeKey reads the key of the node name from the standard input to its end, cuts one trailing line break, and
// keeps its hash in the store of secrets.
func (p program) keepNodeKey(ctx context.Context, name string) error {
	key, err := p.line()
	if err != nil {
		return err
	}
	return p.withStore(ctx, func(db database) error {
		return provision.NodeKey(ctx, db.secrets, name, key)
	})
}
