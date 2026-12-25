package main

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/provision"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
)

// nodeCommand declares the flags --name, --title, and --tls-pin of the command node.
func (p program) nodeCommand(flags *flag.FlagSet) func(context.Context) error {
	name := flags.String(programs.NameFlag, "", "the name of the node whose key the standard input holds")
	title := flags.String(programs.TitleFlag, "", "optional user display name of the node")
	tlsPin := flags.Bool(programs.TLSPinFlag, false, "print the SHA-256 SPKI pin of DUQ_NODES_PORT")
	return func(ctx context.Context) error { return p.keepNodeKey(ctx, *name, *title, *tlsPin) }
}

// keepNodeKey reads the key of the node named text from the standard input to its end, cuts one trailing line break,
// and keeps its hash in the store of secrets; the name is parsed first, then the key. When title is non-empty, it also
// saves the node's display title. When tlsPin is true, it also ensures the nodes TLS certificate exists and prints its
// SPKI pin to stdout.
func (p program) keepNodeKey(ctx context.Context, text, title string, tlsPin bool) error {
	name, err := nodes.ParseName(text)
	if err != nil {
		return err
	}
	line, err := p.line()
	if err != nil {
		return err
	}
	key, err := nodes.ParseKey(line)
	if err != nil {
		return err
	}
	return p.withStore(ctx, func(db database) error {
		if err := provision.NodeKey(ctx, db.secrets, name, key); err != nil {
			return err
		}
		if trimmed := strings.TrimSpace(title); trimmed != "" && db.nodes != nil {
			if err := db.nodes.SetTitle(ctx, name, trimmed); err != nil {
				return err
			}
		}
		if !tlsPin {
			return nil
		}
		_, pin, err := tunneltls.EnsureCert(ctx, db.secrets)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(p.out, pin)
		return err
	})
}
