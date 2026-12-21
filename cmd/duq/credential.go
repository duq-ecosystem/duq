package main

import (
	"context"
	"flag"
	"fmt"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/provision"
)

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
	if adapter.Install == nil {
		return false, fmt.Errorf("DUQ_DEFAULT_CHANNEL: the channel %s declares no check of its credential", name)
	}
	db, err := p.openStore(ctx)
	if err != nil {
		return false, err
	}
	defer db.close()
	return provision.CredentialAccepted(ctx, db.secrets, name, func(ctx context.Context, credential string) (string, error) {
		return p.check(ctx, adapter.Install.Credential, credential, p.variable)
	})
}

// check runs the check of the credential c on answer with the variables value returns, through the program's
// transport, and returns the reason of a refusal, empty when it is accepted.
func (p program) check(ctx context.Context, c channeladapter.Credential, answer string,
	value func(context.Context, string) (string, error),
) (string, error) {
	reason, refused, err := c.Check(ctx, answer, value, p.open.transport)
	if !refused {
		return "", err
	}
	return reason, err
}

// keepCredential reads the credential of the default channel from the standard input to its end, cuts one trailing
// line break, and keeps it in the store of secrets.
func (p program) keepCredential(ctx context.Context) error {
	credential, err := p.line()
	if err != nil {
		return err
	}
	name, _, err := p.channelAdapter()
	if err != nil {
		return err
	}
	db, err := p.openStore(ctx)
	if err != nil {
		return err
	}
	defer db.close()
	return provision.KeepCredential(ctx, db.secrets, name, credential)
}

// variable returns the variable key of the program's environment; an absent or empty one is an error that names it.
func (p program) variable(_ context.Context, key string) (string, error) {
	value, ok := p.env(key)
	if !ok || value == "" {
		return "", fmt.Errorf("%s: not set", key)
	}
	return value, nil
}
