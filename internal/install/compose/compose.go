// Package compose implements the ports Stack and Machine of the installer: the one place where the installer starts a
// program, with the environment it is given and the standard input its command names, and asks the installed core
// over HTTP.
package compose

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/programs"
)

// Host starts the programs of an installation on the machine.
type Host struct {
	// Dir is the install directory, in which every command runs.
	Dir string
	// Environ is the environment, as KEY=value lines, every command runs with; nothing else of the process is inherited.
	Environ []string
	// Out and Err receive what a command prints outside a step.
	Out, Err io.Writer
}

// Stack is the stack of the install directory on Docker Compose.
type Stack struct {
	Host
	// In is the installer's input, the standard input of a dialogue in a container and of no other command.
	In io.Reader
}

// Machine is the host's programs, Docker's images and the installed core, asked over HTTP on the loopback interface.
type Machine struct {
	Host
	// Transport carries the requests that read the version of the core and of the node.
	Transport http.RoundTripper
}

var (
	_ install.Stack   = Stack{}
	_ install.Machine = Machine{}
)

// Compose runs docker compose for the install directory with envFile (when non-empty) and args.
func (s Stack) Compose(ctx context.Context, envFile string, args []string, stdout, stderr io.Writer) error {
	cmd := []string{"compose", "--project-directory", s.Dir}
	if envFile != "" {
		cmd = append(cmd, "--env-file", filepath.Join(s.Dir, envFile))
	}
	return s.run(ctx, nil, stdout, stderr, nil, "docker", append(cmd, args...)...)
}

// InCore runs duq with args in a new container of the core's service and returns its trimmed standard output.
func (s Stack) InCore(ctx context.Context, stdin string, args ...string) (string, error) {
	var out bytes.Buffer
	err := s.run(ctx, strings.NewReader(stdin), &out, s.Err, nil, "docker", oneOff(s.Dir, false, install.CoreService, args...)...)
	return strings.TrimSpace(out.String()), err
}

// Status runs duq <command> --<flag> in a new container of the service and reads its exit status as yes or no.
func (s Stack) Status(ctx context.Context, service, command, flag string, stdout, stderr io.Writer) (bool, error) {
	return answer(s.run(ctx, nil, stdout, stderr, nil, "docker", oneOff(s.Dir, false, service, command, "--"+flag)...))
}

// Dialogue runs duq <command> in a new container of the service on the installer's input and output, with a terminal
// of the installer's kind (TERM) when terminal.
func (s Stack) Dialogue(ctx context.Context, terminal bool, service, command string) error {
	return ended(s.run(ctx, s.In, s.Out, s.Err, nil, "docker", oneOff(s.Dir, terminal, service, command)...))
}

// oneOff returns the arguments of docker that run args in a new container of the service of the stack in dir,
// removed when it ends, without progress lines of Docker Compose: without a terminal, or with one of the installer's
// kind when terminal.
func oneOff(dir string, terminal bool, service string, args ...string) []string {
	tty := []string{"-T"}
	if terminal {
		tty = []string{"-e", "TERM"}
	}
	run := append([]string{"compose", "--project-directory", dir, "--progress", "quiet", "run", "--rm"}, tty...)
	return append(append(run, service), args...)
}

// answer reads the end of a status command: yes for the exit status 0, no for programs.StatusNo, and any other end,
// the exit status 1 of Docker's own failure included, an error.
func answer(err error) (bool, error) {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == programs.StatusNo {
		return false, nil
	}
	return err == nil, err
}

// ended reads the end of a dialogue: programs.StatusInterrupted is install.ErrDialogueInterrupted.
func ended(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == programs.StatusInterrupted {
		return install.ErrDialogueInterrupted
	}
	return err
}

// Run runs program with args, with the variables env besides the environment of the installation.
func (m Machine) Run(ctx context.Context, env []string, stdout, stderr io.Writer, program string, args ...string) error {
	return m.run(ctx, nil, stdout, stderr, env, program, args...)
}

// Pull pulls image.
func (m Machine) Pull(ctx context.Context, image string) error {
	return m.run(ctx, nil, m.Out, m.Err, nil, "docker", "pull", "--quiet", image)
}

// CopyProgram copies the program name of ProgramDir in image, through a container named for this copy that it removes
// by that name whether the copy succeeded, failed or was interrupted, its creation included, and renames it over
// path, so that a running program keeps its own file. The standard error of its commands goes to stderr.
func (m Machine) CopyProgram(ctx context.Context, stderr io.Writer, image, name, path string) (err error) {
	container := "duq-copy-" + strings.ToLower(rand.Text())
	defer func() {
		err = errors.Join(err, m.run(context.WithoutCancel(ctx), nil, io.Discard, stderr, nil,
			"docker", "rm", "--force", container))
	}()
	var archive bytes.Buffer
	if err := m.run(ctx, nil, io.Discard, stderr, nil, "docker", "create", "--name", container, image); err != nil {
		return err
	}
	if err := m.run(ctx, nil, &archive, stderr, nil, "docker", "cp", container+":"+install.ProgramDir+"/"+name, "-"); err != nil {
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

// Version returns the version of the JSON object that GET of path at the port on the loopback interface answers
// with 200.
func (m Machine) Version(ctx context.Context, port, path string) (version string, err error) {
	url := install.Local + port + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return "", err
	}
	resp, err := (&http.Client{Transport: m.Transport}).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: status %d", path, resp.StatusCode)
	}
	var body struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("GET %s: %w", path, err)
	}
	return body.Version, nil
}

// run runs the program name with args in the install directory, with the environment of the installation and the
// lines of extra, and with stdin as its standard input, an empty one when stdin is nil. A failure names its command
// line and wraps its error, the *exec.ExitError of a command that ended with a status other than 0.
func (s Host) run(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, extra []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the installer's commands are named by the installer.
	cmd.Dir = s.Dir
	cmd.Env = append(append(make([]string, 0, len(s.Environ)+len(extra)), s.Environ...), extra...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(cmd.Args, " "), err)
	}
	return nil
}
