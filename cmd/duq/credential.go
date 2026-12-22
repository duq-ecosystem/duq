package main

import (
	"context"
	"flag"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/provision"
)

// credentialCommand declares the flag --status of the command credential.
func (p program) credentialCommand(flags *flag.FlagSet) func(context.Context) error {
	status := flags.Bool(programs.StatusFlag, false, "exit with 0 when the credential is kept and the platform accepts it, with 3 when it is not, and with 2 on an error")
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
		return false, fmt.Errorf("%s: the channel %s declares no check of its credential", environment.Name(func(c *channelConfig) *string { return &c.DefaultChannel }), name)
	}
	var accepted bool
	err = p.withStore(ctx, func(db database) error {
		accepted, err = provision.CredentialAccepted(ctx, db.secrets, name, func(ctx context.Context, credential string) (string, error) {
			return adapter.Install.Credential.Check(ctx, credential, p.env)
		})
		return err
	})
	return accepted, err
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
	return p.withStore(ctx, func(db database) error {
		return provision.KeepCredential(ctx, db.secrets, name, credential)
	})
}
