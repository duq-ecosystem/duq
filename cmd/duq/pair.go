package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/environment"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/pairing"
)

// pairCommand declares the flags --status and --external-id of the command pair.
func (p program) pairCommand(flags *flag.FlagSet) func(context.Context) error {
	status := flags.Bool("status", false, "exit with 0 when an owner is paired, with 1 when none is, and with 2 on an error")
	externalID := flags.String("external-id", "", "pair the owner known in the channel by this identifier, without asking")
	return func(ctx context.Context) error {
		switch {
		case *status:
			return exitStatus(p.paired(ctx))
		case *externalID != "":
			return interrupted(ctx, p.pairByIdentifier(ctx, *externalID))
		default:
			return interrupted(ctx, p.pair(ctx))
		}
	}
}

// pair prints the link of a new pairing code in the default channel, waits for the person who sends the code there,
// makes that person the owner and prints the person's name.
func (p program) pair(ctx context.Context) error {
	code := pairing.Code()
	ch, err := p.pairing(ctx)
	if err != nil {
		return err
	}
	defer ch.close()
	link, err := ch.Link(ctx, code)
	if err != nil {
		return err
	}
	display, err := screen.Measure(p.in, p.out, p.environ)
	if err != nil {
		return err
	}
	terminal := screen.ForPairing(display, p.in, p.out, p.environ)
	if err := terminal.Link(ctx, ch.texts.Link, link); err != nil {
		return err
	}
	return terminal.Wait(ctx, ch.texts.Waiting, func(ctx context.Context) (string, error) {
		peer, err := pairing.Owner(ctx, ch.ids, ch, ch.name, code)
		return "Owner: " + peer.Name, err
	})
}

// pairByIdentifier makes the person known in the default channel by the identifier id the owner, with id as the
// address, and prints it. It asks nobody, the channel included, so it builds no channel.
func (p program) pairByIdentifier(ctx context.Context, id string) error {
	name, _, err := p.channelAdapter()
	if err != nil {
		return err
	}
	db, err := p.openStore(ctx)
	if err != nil {
		return err
	}
	defer db.close()
	if err := pairing.OwnerByIdentifier(ctx, db.identity, name, id); err != nil {
		return err
	}
	_, err = fmt.Fprintf(p.out, "Owner: %s\n", id)
	return err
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

// pairer is the default channel as the pairing uses it: its name, its pairing and its adapter's texts, with the
// identity in the core's database and the closing of that database.
type pairer struct {
	channel.Pairing
	name  string
	texts channeladapter.Texts
	ids   identity.Identity
	close func()
}

// pairing returns the default channel as the pairing uses it; the installer must offer its adapter.
func (p program) pairing(ctx context.Context) (pairer, error) {
	name, adapter, err := p.channelAdapter()
	if err != nil {
		return pairer{}, err
	}
	if adapter.Install == nil {
		return pairer{}, fmt.Errorf("%s: the channel %s cannot pair the owner", environment.Name(func(c *channelConfig) any { return &c.DefaultChannel }), name)
	}
	db, err := p.openStore(ctx)
	if err != nil {
		return pairer{}, err
	}
	ch, err := defaultChannel(ctx, name, adapter, p.env, db.secrets, slog.New(slog.NewJSONHandler(p.err, nil)))
	if err != nil {
		db.close()
		return pairer{}, err
	}
	return pairer{Pairing: ch, name: name, texts: adapter.Install.Texts, ids: db.identity, close: db.close}, nil
}
