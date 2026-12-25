package main

import (
	"context"
	"errors"
	"regexp"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
	"github.com/duq-ecosystem/duq/internal/release"
)

// commitHash is the form of the one argument of duq deploy: a full commit hash in lowercase hexadecimal.
var commitHash = regexp.MustCompile(`^[0-9a-f]{40}$`)

// errNotACommitHash ends duq deploy whose arguments are not one commit hash.
var errNotACommitHash = &codedError{code: 2, err: errors.New("not a commit hash")}

// deploy deploys the commit of the one argument to the install directory, the directory of the running program.
func (p program) deploy(ctx context.Context, args []string) error {
	if len(args) != 1 || !commitHash.MatchString(args[0]) {
		return errNotACommitHash
	}
	dir, err := p.installDir()
	if err != nil {
		return err
	}
	return install.Deploy(ctx, p.deployment(dir), args[0])
}

// deployment returns the options of a deployment to the install directory dir, with the stack and the machine of dir;
// the stack holds no input, for a deployment runs no dialogue.
func (p program) deployment(dir string) install.DeployOptions {
	return install.DeployOptions{Dir: dir, Out: p.out, Err: p.err, Stack: p.open.stack(compose.Stack{Host: p.host(dir)}),
		Machine: p.open.machine(compose.Machine{Host: p.host(dir), Transport: p.open.transport}), Engines: registry.Adapters(), ReleaseKey: release.Key()}
}
