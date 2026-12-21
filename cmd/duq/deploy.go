package main

import (
	"context"
	"errors"
	"regexp"

	"github.com/duq-ecosystem/duq/internal/install"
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
	_, release, err := p.installation(dir)
	if err != nil {
		return err
	}
	o := install.DeployOptions{Dir: dir, Out: p.out, Err: p.err, Release: release}
	return interrupted(ctx, install.Deploy(ctx, o, args[0]))
}
