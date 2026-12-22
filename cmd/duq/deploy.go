package main

import (
	"context"
	"errors"
	"regexp"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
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
	o := install.DeployOptions{Dir: dir, Out: p.out, Err: p.err, Stack: compose.Stack{Host: p.host(dir, nil)},
		Machine: compose.Machine{Host: p.host(dir, nil), Transport: p.open.transport}, Engines: registry.Adapters()}
	return install.Deploy(ctx, o, args[0])
}
