package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"

	"github.com/duq-ecosystem/duq/internal/install"
)

// commitHash is the form of the one argument of duq deploy: a full commit hash in lowercase hexadecimal.
var commitHash = regexp.MustCompile(`^[0-9a-f]{40}$`)

// errNotACommitHash ends duq deploy whose arguments are not one commit hash.
var errNotACommitHash = &codedError{code: 2, err: errors.New("not a commit hash")}

// deploy deploys the commit of the one argument to the install directory, the directory of the running program.
func (p program) deploy(args []string) error {
	if len(args) != 1 || !commitHash.MatchString(args[0]) {
		return errNotACommitHash
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	program, err = filepath.EvalSymlinks(program)
	if err != nil {
		return err
	}
	return untilInterrupted(func(ctx context.Context) error {
		return install.Deploy(ctx, install.DeployOptions{
			Dir:     filepath.Dir(program),
			Hash:    args[0],
			Environ: os.Environ(),
			Out:     p.out,
			Err:     p.err,
		})
	})
}
