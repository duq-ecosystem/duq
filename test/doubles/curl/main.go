// Command curl stands in for curl in the tests of the installer. Its last argument is the address of a vendor's
// installer; it prints a shell script that copies the engine double named by DOCKER_DOUBLE_ENGINE to the path under
// $HOME at which that installer puts its runtime, and prints "runtime installed". When CURL_DOUBLE_EMPTY is set, the
// script does nothing.
package main

import (
	"errors"
	"fmt"
	"os"
)

// executables maps the address of a vendor's installer to the path, under $HOME, of the runtime it installs.
var executables = map[string]string{
	"https://antigravity.google/cli/install.sh": ".local/bin/agy",
	"https://claude.ai/install.sh":              ".local/bin/claude",
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "curl double:", err)
		os.Exit(2)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("no address")
	}
	executable, ok := executables[args[len(args)-1]]
	if !ok {
		return fmt.Errorf("no installer at %s", args[len(args)-1])
	}
	if _, ok := os.LookupEnv("CURL_DOUBLE_EMPTY"); ok {
		return nil
	}
	script := `mkdir -p "$(dirname "$HOME/%[1]s")" && cp '%[2]s' "$HOME/%[1]s" && echo "runtime installed"` + "\n"
	_, err := fmt.Fprintf(os.Stdout, script, executable, os.Getenv("DOCKER_DOUBLE_ENGINE"))
	return err
}
