// Command fakesystemctl stands in for systemctl in tests: it appends its arguments, joined by spaces, as one line to
// the file named by FAKE_SYSTEMCTL_LOG and exits with the code in FAKE_SYSTEMCTL_EXIT; when that code is not 0 it first
// writes the line "systemctl failed" to standard error.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	code, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakesystemctl:", err)
		os.Exit(2)
	}
	if code != 0 {
		fmt.Fprintln(os.Stderr, "systemctl failed")
	}
	os.Exit(code)
}

func run() (int, error) {
	code, err := strconv.Atoi(os.Getenv("FAKE_SYSTEMCTL_EXIT"))
	if err != nil {
		return 0, fmt.Errorf("FAKE_SYSTEMCTL_EXIT: %w", err)
	}
	f, err := os.OpenFile(os.Getenv("FAKE_SYSTEMCTL_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	_, err = fmt.Fprintln(f, strings.Join(os.Args[1:], " "))
	return code, errors.Join(err, f.Close())
}
