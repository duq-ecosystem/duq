package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/identity"
	identitypg "github.com/duq-ecosystem/duq/internal/identity/postgres"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// pairCommand declares the flags --status and --external-id of the command pair.
func pairCommand(flags *flag.FlagSet) func() error {
	status := flags.Bool("status", false, "exit with 0 when an owner is paired, with 1 when none is, and with 2 on an error")
	externalID := flags.String("external-id", "", "pair the owner known in the channel by this identifier, without asking")
	return func() error {
		switch {
		case *status:
			return PairStatus()
		case *externalID != "":
			return PairByIdentifier(*externalID)
		default:
			return Pair()
		}
	}
}

// Pair prints the link of a new pairing code in the default channel, waits for the person who sends the code there, makes that person
// the owner and prints the person's name.
func Pair() error {
	return untilInterrupted(func(ctx context.Context) error {
		code, err := pairingCode()
		if err != nil {
			return err
		}
		ids, p, closeDatabase, err := pairing(ctx)
		if err != nil {
			return err
		}
		defer closeDatabase()
		link, err := p.Link(ctx, code)
		if err != nil {
			return err
		}
		terminal := screen.ForPairing(os.Stdin, os.Stdout)
		if err := terminal.Link(ctx, p.texts.Link, link); err != nil {
			return err
		}
		err = terminal.Wait(ctx, p.texts.Waiting, func(ctx context.Context) (string, error) {
			peer, err := p.Paired(ctx, code)
			if err != nil {
				return "", err
			}
			account := identity.Account{Channel: p.name, ExternalID: peer.ExternalID, Address: peer.Address}
			if _, err := ids.PairOwner(ctx, account); err != nil {
				return "", err
			}
			return "Owner: " + peer.Name, nil
		})
		if errors.Is(err, screen.ErrInterrupted) {
			return errInterrupted
		}
		return err
	})
}

// PairByIdentifier makes the person known in the channel by the identifier id the owner, with id as the address, and
// prints it. It asks nobody.
func PairByIdentifier(id string) error {
	return untilInterrupted(func(ctx context.Context) error {
		ids, p, closeDatabase, err := pairing(ctx)
		if err != nil {
			return err
		}
		defer closeDatabase()
		if _, err := ids.PairOwner(ctx, identity.Account{Channel: p.name, ExternalID: id, Address: id}); err != nil {
			return err
		}
		_, err = fmt.Fprintf(os.Stdout, "Owner: %s\n", id)
		return err
	})
}

// PairStatus asks the database whether an owner is paired. It returns errStatus when none is, and an error that ends
// the program with the exit status 2 when it cannot tell, so that the two are told apart.
func PairStatus() error {
	paired, err := pairStatus()
	switch {
	case err != nil:
		return &codedError{code: 2, err: err}
	case !paired:
		return errStatus
	default:
		return nil
	}
}

// pairStatus reports whether an owner is paired.
func pairStatus() (bool, error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	var cfg databaseConfig
	if err := parse(&cfg); err != nil {
		return false, err
	}
	pool, err := openDatabase(ctx, cfg)
	if err != nil {
		return false, err
	}
	defer pool.Close()
	_, _, paired, err := identitypg.New(pool).Owner(ctx)
	return paired, err
}

// pairer is the default channel as the pairing uses it: its name, its pairing and its adapter's texts.
type pairer struct {
	channel.Pairing
	name  string
	texts channel.Texts
}

// pairing returns the identity in the core's database and the default channel, which must implement the pairing; the
// returned function closes the database.
func pairing(ctx context.Context) (*identitypg.Identity, pairer, func(), error) {
	var cfg databaseConfig
	if err := parse(&cfg); err != nil {
		return nil, pairer{}, nil, err
	}
	ch, adapter, err := defaultChannel(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err != nil {
		return nil, pairer{}, nil, err
	}
	p, ok := ch.(channel.Pairing)
	if !ok || adapter.Pairing == nil {
		return nil, pairer{}, nil, fmt.Errorf("DUQ_DEFAULT_CHANNEL: the channel %s cannot pair the owner", ch.Name())
	}
	pool, err := openDatabase(ctx, cfg)
	if err != nil {
		return nil, pairer{}, nil, err
	}
	return identitypg.New(pool), pairer{Pairing: p, name: ch.Name(), texts: adapter.Pairing.Texts}, pool.Close, nil
}

// openDatabase opens the core's database and applies its migrations, as the core does at its start.
func openDatabase(ctx context.Context, cfg databaseConfig) (*pgxpool.Pool, error) {
	pgConfig, err := pgxpool.ParseConfig(cfg.PostgresDSN)
	if err != nil {
		return nil, fmt.Errorf("DUQ_POSTGRES_DSN: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, pgConfig)
	if err != nil {
		return nil, err
	}
	if err := prepare(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// codeAlphabet is the alphabet of a pairing code: capital letters and digits without the look-alikes I, O, 0 and 1.
// It has 32 characters, so a random byte modulo 32 picks each of them equally often.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// codeLength is the number of characters of a pairing code.
const codeLength = 8

// pairingCode returns a new pairing code of random characters of codeAlphabet.
func pairingCode() (string, error) {
	b := make([]byte, codeLength)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b), nil
}
