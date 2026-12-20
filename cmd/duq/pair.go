package main

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/secrets"
	secretspg "github.com/duq-ecosystem/duq/internal/secrets/postgres"
)

// pairCommand declares the flags --status and --external-id of the command pair.
func (p program) pairCommand(flags *flag.FlagSet) func(context.Context) error {
	status := flags.Bool("status", false, "exit with 0 when an owner is paired, with 1 when none is, and with 2 on an error")
	externalID := flags.String("external-id", "", "pair the owner known in the channel by this identifier, without asking")
	return func(ctx context.Context) error {
		switch {
		case *status:
			return p.pairStatus(ctx)
		case *externalID != "":
			return interrupted(ctx, p.pairByIdentifier(ctx, *externalID))
		default:
			return interrupted(ctx, p.pair(ctx))
		}
	}
}

// pair prints the link of a new pairing code in the default channel, waits for the person who sends the code there, makes that person
// the owner and prints the person's name.
func (p program) pair(ctx context.Context) error {
	code, err := pairingCode()
	if err != nil {
		return err
	}
	ids, ch, closeDatabase, err := p.pairing(ctx)
	if err != nil {
		return err
	}
	defer closeDatabase()
	link, err := ch.Link(ctx, code)
	if err != nil {
		return err
	}
	terminal := screen.ForPairing(p.in, p.out)
	if err := terminal.Link(ctx, ch.texts.Link, link); err != nil {
		return err
	}
	return terminal.Wait(ctx, ch.texts.Waiting, func(ctx context.Context) (string, error) {
		peer, err := ch.Paired(ctx, code)
		if err != nil {
			return "", err
		}
		account := identity.Account{Channel: ch.name, ExternalID: peer.ExternalID, Address: peer.Address}
		if _, err := ids.PairOwner(ctx, account); err != nil {
			return "", err
		}
		return "Owner: " + peer.Name, nil
	})
}

// pairByIdentifier makes the person known in the channel by the identifier id the owner, with id as the address, and
// prints it. It asks nobody.
func (p program) pairByIdentifier(ctx context.Context, id string) error {
	ids, ch, closeDatabase, err := p.pairing(ctx)
	if err != nil {
		return err
	}
	defer closeDatabase()
	if _, err := ids.PairOwner(ctx, identity.Account{Channel: ch.name, ExternalID: id, Address: id}); err != nil {
		return err
	}
	_, err = fmt.Fprintf(p.out, "Owner: %s\n", id)
	return err
}

// pairStatus asks the database whether an owner is paired. It returns errStatus when none is, and an error that ends
// the program with the exit status 2 when it cannot tell, so that the two are told apart.
func (p program) pairStatus(ctx context.Context) error {
	paired, err := p.paired(ctx)
	switch {
	case err != nil:
		return &codedError{code: 2, err: err}
	case !paired:
		return errStatus
	default:
		return nil
	}
}

// paired reports whether an owner is paired.
func (p program) paired(ctx context.Context) (bool, error) {
	var cfg databaseConfig
	if err := parse(p.env, &cfg); err != nil {
		return false, err
	}
	db, err := p.openDatabase(ctx, cfg)
	if err != nil {
		return false, err
	}
	defer db.close()
	_, _, paired, err := db.identity.Owner(ctx)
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
func (p program) pairing(ctx context.Context) (identity.Identity, pairer, func(), error) {
	name, adapter, err := p.channelAdapter()
	if err != nil {
		return nil, pairer{}, nil, err
	}
	db, store, err := p.openStore(ctx)
	if err != nil {
		return nil, pairer{}, nil, err
	}
	ch, err := defaultChannel(ctx, name, adapter, p.env, store, p.open.transport, slog.New(slog.NewJSONHandler(p.err, nil)))
	if err != nil {
		db.close()
		return nil, pairer{}, nil, err
	}
	pairing, ok := ch.(channel.Pairing)
	if !ok || adapter.Pairing == nil {
		db.close()
		return nil, pairer{}, nil, fmt.Errorf("DUQ_DEFAULT_CHANNEL: the channel %s cannot pair the owner", ch.Name())
	}
	return db.identity, pairer{Pairing: pairing, name: ch.Name(), texts: adapter.Pairing.Texts}, db.close, nil
}

// StoreConfig is the key of the store of secrets: what the core and every command that opens the store need.
type StoreConfig struct {
	StoreKey string `env:"DUQ_STORE_KEY,required,notEmpty"`
}

// openStore opens the core's database and applies its migrations, and returns it with the store of secrets in it,
// sealed under DUQ_STORE_KEY.
func (p program) openStore(ctx context.Context) (database, secrets.Store, error) {
	var cfg databaseConfig
	if err := parse(p.env, &cfg); err != nil {
		return database{}, nil, err
	}
	var key StoreConfig
	if err := parse(p.env, &key); err != nil {
		return database{}, nil, err
	}
	sealer, err := secretspg.NewSealer(key.StoreKey)
	if err != nil {
		return database{}, nil, err
	}
	db, err := p.openDatabase(ctx, cfg)
	if err != nil {
		return database{}, nil, err
	}
	return db, db.secrets(sealer), nil
}

// openDatabase opens the core's database and applies its migrations, as the core does at its start.
func (p program) openDatabase(ctx context.Context, cfg databaseConfig) (database, error) {
	pgConfig, err := pgxpool.ParseConfig(cfg.PostgresDSN)
	if err != nil {
		return database{}, fmt.Errorf("DUQ_POSTGRES_DSN: %w", err)
	}
	return p.prepared(ctx, pgConfig)
}

// prepared opens the core's database of pgConfig and applies its migrations.
func (p program) prepared(ctx context.Context, pgConfig *pgxpool.Config) (database, error) {
	db, err := p.open.database(ctx, pgConfig)
	if err != nil {
		return database{}, err
	}
	if err := db.prepare(ctx); err != nil {
		db.close()
		return database{}, err
	}
	return db, nil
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
