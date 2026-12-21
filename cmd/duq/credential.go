package main

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// errEmptyCredential is the error of a standard input that holds no credential.
var errEmptyCredential = errors.New("the credential is empty")

// credentialCommand declares the flag --status of the command credential.
func (p program) credentialCommand(flags *flag.FlagSet) func(context.Context) error {
	status := flags.Bool("status", false, "exit with 0 when the credential is kept and the platform accepts it, with 1 when it is not, and with 2 on an error")
	return func(ctx context.Context) error {
		if *status {
			return interrupted(ctx, exitStatus(p.credentialAccepted(ctx)))
		}
		return interrupted(ctx, p.keepCredential(ctx))
	}
}

// credentialAccepted reports whether the credential of the default channel is kept and the platform accepts it.
func (p program) credentialAccepted(ctx context.Context) (bool, error) {
	name, adapter, err := p.channelAdapter()
	if err != nil {
		return false, err
	}
	db, store, err := p.openStore(ctx)
	if err != nil {
		return false, err
	}
	defer db.close()
	credential, err := store.Get(ctx, secrets.Channel(name))
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	case adapter.Install == nil:
		return false, fmt.Errorf("DUQ_DEFAULT_CHANNEL: the channel %s declares no check of its credential", name)
	}
	refusal, err := adapter.Install.Credential.Check(ctx, credential, p.variable, p.open.transport)
	return refusal == "", err
}

// keepCredential reads the credential of the default channel from the standard input to its end, cuts one trailing
// line break, refuses an empty value and keeps it in the store of secrets.
func (p program) keepCredential(ctx context.Context) error {
	credential, err := p.line()
	if err != nil {
		return err
	}
	if credential == "" {
		return errEmptyCredential
	}
	name, _, err := p.channelAdapter()
	if err != nil {
		return err
	}
	db, store, err := p.openStore(ctx)
	if err != nil {
		return err
	}
	defer db.close()
	return store.Put(ctx, secrets.Channel(name), credential)
}

// variable returns the variable key of the program's environment; an absent or empty one is an error that names it.
func (p program) variable(_ context.Context, key string) (string, error) {
	value, ok := p.env(key)
	if !ok || value == "" {
		return "", fmt.Errorf("%s: not set", key)
	}
	return value, nil
}
