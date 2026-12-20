package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// DeployOptions is what a deployment runs with.
type DeployOptions struct {
	// Dir is the absolute path of the install directory.
	Dir string
	// Hash is the commit to deploy.
	Hash string
	// Environ is the environment the installation of the commit runs with, besides DUQ_IMAGE.
	Environ []string
	Out     io.Writer
	Err     io.Writer
}

// Deploy deploys the commit to the install directory: it pulls the commit's image, of the repository that DUQ_IMAGE of
// .env names, replaces the directory's duq with the image's, runs that program's installation without a terminal, and
// verifies that the core and the node report the commit as their version. The first step that fails ends it. Only a
// commit of master has a published image, so a commit of no other branch gets past the pull.
func Deploy(ctx context.Context, o DeployOptions) error {
	env, err := installed(o.Dir)
	if err != nil {
		return err
	}
	image := env[keyImage]
	if i := strings.LastIndex(image, ":"); i >= 0 {
		image = image[:i]
	}
	image += ":" + o.Hash
	if err := deployCommand(ctx, o, nil, "docker", "pull", "--quiet", image).Run(); err != nil {
		return err
	}
	program := filepath.Join(o.Dir, "duq")
	if err := replaceProgram(ctx, o, image, program); err != nil {
		return err
	}
	if err := deployCommand(ctx, o, append(o.Environ, keyImage+"="+image), program, "install", "--dir", o.Dir).Run(); err != nil {
		return err
	}
	if env, err = installed(o.Dir); err != nil {
		return err
	}
	for _, path := range []string{"/health", "/nodes/" + env[keyNodeName]} {
		if err := verifyVersion(ctx, "http://127.0.0.1:"+env[keyHTTPPort], path, o.Hash); err != nil {
			return err
		}
	}
	return nil
}

// installed returns the variables of the .env of the install directory dir; a directory without one is no installation.
func installed(dir string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, ".env")) //nolint:gosec // G304: the .env of the install directory the owner named.
	if err != nil {
		return nil, err
	}
	return parseEnv(string(data)), nil
}

// replaceProgram replaces program with the duq of image by renaming a copy over it, so that the running program keeps
// its own file. On failure it removes the copy.
func replaceProgram(ctx context.Context, o DeployOptions, image, program string) error {
	f, err := os.CreateTemp(filepath.Dir(program), filepath.Base(program)+".*")
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	if err := copyProgram(ctx, o, image, f.Name()); err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	if err := os.Chmod(f.Name(), 0o755); err != nil { //nolint:gosec // G302: the installed program is executable by all.
		return errors.Join(err, os.Remove(f.Name()))
	}
	return os.Rename(f.Name(), program)
}

// copyProgram copies /usr/local/bin/duq of image to path through a container it removes whether the copy succeeded or
// not.
func copyProgram(ctx context.Context, o DeployOptions, image, path string) (err error) {
	var created strings.Builder
	create := deployCommand(ctx, o, nil, "docker", "create", image)
	create.Stdout = &created
	if err := create.Run(); err != nil {
		return err
	}
	container := strings.TrimSpace(created.String())
	defer func() {
		remove := deployCommand(ctx, o, nil, "docker", "rm", container)
		remove.Stdout = io.Discard
		err = errors.Join(err, remove.Run())
	}()
	return deployCommand(ctx, o, nil, "docker", "cp", "--quiet", container+":/usr/local/bin/duq", path).Run()
}

// deployCommand returns the command of name and args, on the deployment's writers and without a terminal, with environ
// as its environment, or that of the deployment when environ is nil. Its Run fails with the command line.
func deployCommand(ctx context.Context, o DeployOptions, environ []string, name string, args ...string) *commandLine {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the deployment's commands are named by this package.
	cmd.Dir = o.Dir
	cmd.Env = environ
	cmd.Stdout, cmd.Stderr = o.Out, o.Err
	return &commandLine{Cmd: cmd}
}

// commandLine is a command whose failure names its command line.
type commandLine struct {
	*exec.Cmd
}

func (c *commandLine) Run() error {
	if err := c.Cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(c.Args, " "), err)
	}
	return nil
}

// verifyVersion checks that GET path of the server at base answers 200 with a JSON object whose version is hash.
func verifyVersion(ctx context.Context, base, path, hash string) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, http.NoBody)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", path, resp.StatusCode)
	}
	var body struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return fmt.Errorf("GET %s: %w", path, err)
	}
	if body.Version != hash {
		return fmt.Errorf("GET %s: version %s, want %s", path, body.Version, hash)
	}
	return nil
}
