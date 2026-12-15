// Command docker stands in for docker in the tests of the installer. It appends its arguments, joined by spaces, as
// one line to the file named by DOCKER_DOUBLE_LOG. When DOCKER_DOUBLE_FAIL is "<status>:<text>" and the line contains
// the text, it writes "docker failed" to standard error and exits with the status. Otherwise:
//
//	compose … cp <source> <destination>  copies the node double named by DOCKER_DOUBLE_NODE to the destination, as an
//	                                     executable
//	compose … run … login --status       runs the engine double named by DOCKER_DOUBLE_ENGINE with "login --status"
//	compose … run … login                runs the engine double with "login --no-browser"
//
// and exits with 0 for every other call. The engine double gets the standard streams and its exit status is passed
// on.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "docker double:", err)
		os.Exit(2)
	}
	os.Exit(code)
}

func run(args []string) (int, error) {
	line := strings.Join(args, " ")
	if err := record(line); err != nil {
		return 0, err
	}
	if status, text, ok := strings.Cut(os.Getenv("DOCKER_DOUBLE_FAIL"), ":"); ok && strings.Contains(line, text) {
		code, err := strconv.Atoi(status)
		if err != nil {
			return 0, fmt.Errorf("DOCKER_DOUBLE_FAIL: %w", err)
		}
		fmt.Fprintln(os.Stderr, "docker failed")
		return code, nil
	}
	switch {
	case slices.Contains(args, "cp"):
		return 0, copyNode(args[len(args)-1])
	case slices.Equal(args[len(args)-2:], []string{"login", "--status"}):
		return engine("login", "--status")
	case args[len(args)-1] == "login":
		return engine("login", "--no-browser")
	default:
		return 0, nil
	}
}

// record appends the line to the log.
func record(line string) error {
	f, err := os.OpenFile(os.Getenv("DOCKER_DOUBLE_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, line)
	return errors.Join(err, f.Close())
}

// copyNode writes the node double to destination as an executable.
func copyNode(destination string) error {
	data, err := os.ReadFile(os.Getenv("DOCKER_DOUBLE_NODE"))
	if err != nil {
		return err
	}
	return os.WriteFile(destination, data, 0o700) //nolint:gosec // G306: the copy is a program, run by its owner.
}

// engine runs the engine double with args on the standard streams and returns its exit status.
func engine(args ...string) (int, error) {
	cmd := exec.Command(os.Getenv("DOCKER_DOUBLE_ENGINE"), args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 0, err
}
