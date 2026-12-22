package manager

import (
	"strconv"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// serverLine returns the line of a server in a search.
func serverLine(name, title, description string, key bool) string {
	line := name + " — " + title + ": " + description
	if key {
		line += " (needs a key)"
	}
	return line
}

// title returns the title of the registry entry e, or its name when it has none.
func title(e connectors.Entry) string {
	if e.Title == "" {
		return e.Name
	}
	return e.Title
}

// notConnected returns the answer about the connector name that is not kept.
func notConnected(name string) string {
	return "No MCP server is connected as " + name + "."
}

// names returns the names joined by commas, or none when there is none.
func names(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, ", ")
}

// toolCount returns the number of tools with its noun: "1 tool", or "<n> tools" for every other number.
func toolCount(n int) string {
	if n == 1 {
		return "1 tool"
	}
	return strconv.Itoa(n) + " tools"
}

// states returns the states of a tool as "asks, free or off".
func states() string {
	names := make([]string, 0, len(connectors.States()))
	for _, s := range connectors.States() {
		names = append(names, string(s))
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}
