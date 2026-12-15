// Command curl stands in for curl in the tests of the installer: whatever its arguments, it prints a shell script that
// copies the engine double named by DOCKER_DOUBLE_ENGINE to $HOME/.local/bin/agy and prints "runtime installed", as
// the vendor's installer would put the runtime there. When CURL_DOUBLE_EMPTY is set, the script does nothing.
package main

import (
	"fmt"
	"os"
)

func main() {
	if _, ok := os.LookupEnv("CURL_DOUBLE_EMPTY"); ok {
		return
	}
	script := `mkdir -p "$HOME/.local/bin" && cp '%s' "$HOME/.local/bin/agy" && echo "runtime installed"` + "\n"
	if _, err := fmt.Fprintf(os.Stdout, script, os.Getenv("DOCKER_DOUBLE_ENGINE")); err != nil {
		fmt.Fprintln(os.Stderr, "curl double:", err)
		os.Exit(2)
	}
}
