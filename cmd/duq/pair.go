package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/pairing"
	"github.com/duq-ecosystem/duq/internal/programs"
)

// pairCommand declares the flag --status of the command pair.
func (p program) pairCommand(flags *flag.FlagSet) func(context.Context) error {
	status := flags.Bool(programs.StatusFlag, false, "exit with 0 when an owner is paired, with 3 when none is, and with 2 on an error")
	return func(ctx context.Context) error {
		if *status {
			return interrupted(ctx, exitStatus(p.paired(ctx)))
		}
		return interrupted(ctx, p.pair(ctx))
	}
}

// pair prints the link of a new pairing code in the default channel, waits for the person who sends the code there,
// makes that person the owner and prints the person's name. The installer must offer the channel's adapter.
func (p program) pair(ctx context.Context) error {
	code := pairing.Code()
	name, adapter, err := p.channelAdapter()
	if err != nil {
		return err
	}
	if adapter.Install == nil {
		return fmt.Errorf("%s: the channel %s cannot pair the owner", environment.Name(func(c *channelConfig) *string { return &c.DefaultChannel }), name)
	}
	return p.withStore(ctx, func(db database) error {
		ch, err := defaultChannel(ctx, name, adapter, p.env, db.secrets, slog.New(slog.NewJSONHandler(p.err, nil)))
		if err != nil {
			return err
		}
		link, err := ch.Link(ctx, code)
		if err != nil {
			return err
		}
		display, err := screen.Measure(p.in, p.out, p.environ)
		if err != nil {
			return err
		}
		terminal := screen.ForPairing(display, p.in, p.out, p.environ)
		if err := terminal.Link(ctx, adapter.Install.Texts.Link, link); err != nil {
			return err
		}
		return terminal.Wait(ctx, adapter.Install.Texts.Waiting, func(ctx context.Context) (string, error) {
			peer, err := pairing.Owner(ctx, db.identity, ch, name, code)
			return "Owner: " + peer.Name, err
		})
	})
}

// paired reports whether an owner is paired. It applies no migration: it asks the database the core has prepared.
func (p program) paired(ctx context.Context) (bool, error) {
	db, err := p.openDatabase(ctx)
	if err != nil {
		return false, err
	}
	defer db.close()
	_, _, paired, err := db.identity.Owner(ctx)
	return paired, err
}
