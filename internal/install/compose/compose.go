// Package compose is the stack of an installation on Docker Compose: the one place where the installer starts a
// program, with the environment it is given.
package compose

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/install"
)

// Stack runs the commands of an installation.
type Stack struct {
	// Dir is the install directory, in which every command runs.
	Dir string
	// Environ is the environment, as KEY=value lines, every command runs with; nothing else of the process is inherited.
	Environ []string
	// Home is the home directory of the installing user, in which the installer of a runtime runs.
	Home string
	// In, Out and Err are the installer's streams: In is the standard input of docker compose, Out and Err receive
	// what duq prints in the core's container.
	In       io.Reader
	Out, Err io.Writer
	// Transport carries the requests that read the version of the core and of the node.
	Transport http.RoundTripper
}

var (
	_ install.Stack   = Stack{}
	_ install.Release = Stack{}
)

// Compose runs docker compose for the install directory with args.
func (s Stack) Compose(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	return s.run(ctx, s.In, stdout, stderr, nil, "docker", append([]string{"compose", "--project-directory", s.Dir}, args...)...)
}

// InCore runs duq with args in a new container of the service duq, without progress lines of Docker Compose.
func (s Stack) InCore(ctx context.Context, stdin string, args ...string) error {
	compose := append([]string{"compose", "--project-directory", s.Dir, "--progress", "quiet", "run", "--rm", "-T", "duq"}, args...)
	return s.run(ctx, strings.NewReader(stdin), s.Out, s.Err, nil, "docker", compose...)
}

// Shell runs the command with sh, the installer's input on its standard input and HOME set to the home directory.
func (s Stack) Shell(ctx context.Context, command string, stdout, stderr io.Writer) error {
	return s.run(ctx, s.In, stdout, stderr, []string{"HOME=" + s.Home}, "sh", "-c", command)
}

// Program runs the program at path with args and without a standard input.
func (s Stack) Program(ctx context.Context, extra []string, stdout, stderr io.Writer, path string, args ...string) error {
	return s.run(ctx, nil, stdout, stderr, extra, path, args...)
}

// Pull pulls image.
func (s Stack) Pull(ctx context.Context, image string) error {
	return s.run(ctx, nil, s.Out, s.Err, nil, "docker", "pull", "--quiet", image)
}

// CopyProgram copies /usr/local/bin/duq of image, through a container it removes whether the copy succeeded or not,
// and renames it over path, so that a running program keeps its own file.
func (s Stack) CopyProgram(ctx context.Context, image, path string) (err error) {
	var created, archive bytes.Buffer
	if err := s.run(ctx, nil, &created, s.Err, nil, "docker", "create", image); err != nil {
		return err
	}
	container := strings.TrimSpace(created.String())
	defer func() { err = errors.Join(err, s.run(ctx, nil, io.Discard, s.Err, nil, "docker", "rm", container)) }()
	if err := s.run(ctx, nil, &archive, s.Err, nil, "docker", "cp", container+":/usr/local/bin/duq", "-"); err != nil {
		return err
	}
	files := tar.NewReader(&archive)
	if _, err := files.Next(); err != nil {
		return err
	}
	program, err := io.ReadAll(files)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, program, 0o755)
}

// Version returns the version of the JSON object that GET url answers with 200.
func (s Stack) Version(ctx context.Context, url string) (version string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return "", err
	}
	resp, err := (&http.Client{Transport: s.Transport}).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	var body struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("GET %s: %w", url, err)
	}
	return body.Version, nil
}

// run runs the program name with args in the install directory, with the environment of the stack and the lines of
// extra. A failure names its command line; a command that ended with a status other than 0 is an install.ExitError.
func (s Stack) run(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, extra []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the installer's commands are named by the installer.
	cmd.Dir = s.Dir
	cmd.Env = append(append(make([]string, 0, len(s.Environ)+len(extra)), s.Environ...), extra...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		err = install.ExitError(exitErr.ExitCode())
	}
	if err != nil {
		return fmt.Errorf("%s: %w", strings.Join(cmd.Args, " "), err)
	}
	return nil
}
