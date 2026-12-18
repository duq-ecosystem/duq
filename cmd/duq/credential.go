package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// errEmptyCredential is the error of a standard input that holds no credential.
var errEmptyCredential = errors.New("the credential is empty")

// credentialCommand declares the flag --status of the command credential.
func (p program) credentialCommand(flags *flag.FlagSet) func() error {
	status := flags.Bool("status", false, "exit with 0 when the credential is kept and the platform accepts it, with 1 when it is not, and with 2 on an error")
	return func() error {
		if *status {
			return p.credentialStatus()
		}
		return p.keepCredential()
	}
}

// credentialStatus asks the store whether the credential of the default channel is kept. It returns errStatus when
// it is not, and an error that ends the program with the exit status 2 when it cannot tell.
func (p program) credentialStatus() error {
	return untilInterrupted(func(ctx context.Context) error {
		name, adapter, store, closeDatabase, err := p.channelStore(ctx)
		if err != nil {
			return &codedError{code: 2, err: err}
		}
		defer closeDatabase()
		credential, err := store.Get(ctx, credentialName(name))
		switch {
		case errors.Is(err, secrets.ErrNotFound):
			return errStatus
		case err != nil:
			return &codedError{code: 2, err: err}
		}
		if adapter.Pairing == nil {
			return &codedError{code: 2, err: fmt.Errorf("DUQ_DEFAULT_CHANNEL: the channel %s declares no check of its credential", name)}
		}
		refusal, err := adapter.Pairing.Credential.Check(ctx, credential, p.variable, p.open.transport)
		switch {
		case err != nil:
			return &codedError{code: 2, err: err}
		case refusal != "":
			return errStatus
		}
		return nil
	})
}

// keepCredential reads the credential of the default channel from the standard input to its end, cuts one trailing
// line break, refuses an empty value and keeps it in the store of secrets.
func (p program) keepCredential() error {
	input, err := io.ReadAll(p.in)
	if err != nil {
		return err
	}
	credential := strings.TrimSuffix(string(input), "\n")
	if credential == "" {
		return errEmptyCredential
	}
	return untilInterrupted(func(ctx context.Context) error {
		name, _, store, closeDatabase, err := p.channelStore(ctx)
		if err != nil {
			return err
		}
		defer closeDatabase()
		return store.Put(ctx, credentialName(name), credential)
	})
}

// channelStore returns the name of the default channel, its adapter and the store of secrets in the core's database,
// with the schema applied; the returned function closes the database.
func (p program) channelStore(ctx context.Context) (string, channel.Adapter, secrets.Store, func(), error) {
	var cfg databaseConfig
	if err := parse(p.env, &cfg); err != nil {
		return "", channel.Adapter{}, nil, nil, err
	}
	sealer, err := p.sealer()
	if err != nil {
		return "", channel.Adapter{}, nil, nil, err
	}
	name, adapter, err := p.channelAdapter()
	if err != nil {
		return "", channel.Adapter{}, nil, nil, err
	}
	db, err := p.openDatabase(ctx, cfg)
	if err != nil {
		return "", channel.Adapter{}, nil, nil, err
	}
	return name, adapter, db.secrets(sealer), db.close, nil
}

// variable returns the variable key of the program's environment; an absent or empty one is an error that names it.
func (p program) variable(_ context.Context, key string) (string, error) {
	value, ok := p.env(key)
	if !ok || value == "" {
		return "", fmt.Errorf("%s: not set", key)
	}
	return value, nil
}
