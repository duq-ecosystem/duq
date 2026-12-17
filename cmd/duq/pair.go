package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/channel/telegram"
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

// pairConfig is what pairing needs: the core's database and the channel the owner is paired in.
type pairConfig struct {
	PostgresDSN         string  `env:"DUQ_POSTGRES_DSN,required,notEmpty"`
	TelegramToken       string  `env:"DUQ_TELEGRAM_BOT_TOKEN,required,notEmpty"`
	TelegramAPIURL      url.URL `env:"DUQ_TELEGRAM_API_URL,required,notEmpty"`
	TelegramPollTimeout int     `env:"DUQ_TELEGRAM_POLL_TIMEOUT,required,notEmpty"`
}

// Pair prints the link of a new pairing code, waits for the person who sends the code to the bot, makes that person
// the owner and prints the person's name.
func Pair() error {
	return untilInterrupted(func(ctx context.Context) error {
		code, err := pairingCode()
		if err != nil {
			return err
		}
		ids, tg, closeDatabase, err := pairing(ctx)
		if err != nil {
			return err
		}
		defer closeDatabase()
		link, err := tg.Link(ctx, code)
		if err != nil {
			return err
		}
		terminal := screen.ForPairing(os.Stdin, os.Stdout)
		if err := terminal.Link(ctx, "Open this link in Telegram", link); err != nil {
			return err
		}
		err = terminal.Wait(ctx, "Waiting for you in Telegram", func(ctx context.Context) (string, error) {
			peer, err := tg.Paired(ctx, code)
			if err != nil {
				return "", err
			}
			account := identity.Account{Channel: tg.Name(), ExternalID: peer.ExternalID, Address: peer.Address}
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
		ids, tg, closeDatabase, err := pairing(ctx)
		if err != nil {
			return err
		}
		defer closeDatabase()
		if _, err := ids.PairOwner(ctx, identity.Account{Channel: tg.Name(), ExternalID: id, Address: id}); err != nil {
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

// pairing returns the identity in the core's database and the Telegram channel the configuration names; the returned
// function closes the database.
func pairing(ctx context.Context) (*identitypg.Identity, *telegram.Channel, func(), error) {
	var cfg pairConfig
	if err := parse(&cfg); err != nil {
		return nil, nil, nil, err
	}
	tg, err := telegram.New(telegram.Config{
		Token:       cfg.TelegramToken,
		APIURL:      cfg.TelegramAPIURL.String(),
		PollTimeout: cfg.TelegramPollTimeout,
	}, slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err != nil {
		return nil, nil, nil, err
	}
	pool, err := openDatabase(ctx, databaseConfig{PostgresDSN: cfg.PostgresDSN})
	if err != nil {
		return nil, nil, nil, err
	}
	return identitypg.New(pool), tg, pool.Close, nil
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
