package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// installation is the installation the node's own program lies in, run with the node's environment lookup.
type installation func(key string) (string, bool)

// Switch runs duq switch engine, where duq is the program of that name in the directory of the node's own executable,
// with the environment switchEnvironment makes of the node's environment. It returns nil when the program exits with
// 0; otherwise an error whose text is what the program wrote to its standard error, or the error of its start when it
// wrote nothing.
func (env installation) Switch(ctx context.Context, engine string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	self, err = filepath.EvalSymlinks(self)
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(self), "duq"), "switch", engine) //nolint:gosec // G204: the program duq beside this program's own executable.
	cmd.Env = switchEnvironment(env)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if text := strings.TrimSpace(stderr.String()); text != "" {
			return errors.New(text)
		}
		return err
	}
	return nil
}

// switchEnvironment is the environment of the switch: HOME and PATH as env holds them, each left out when env does not
// hold it.
func switchEnvironment(env func(key string) (string, bool)) []string {
	var environ []string
	for _, key := range []string{"HOME", "PATH"} {
		if value, ok := env(key); ok {
			environ = append(environ, key+"="+value)
		}
	}
	return environ
}
