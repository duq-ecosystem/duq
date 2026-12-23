package manager

import (
	"strconv"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// unchecked is the mark of a server that is not shipped with Duq, which the project did not check: on its line in a
// search and on the card of its connection.
const unchecked = "not checked by Duq"

// serverLine returns the line of a server in a search, which ends with its marks, each in brackets.
func serverLine(name, title, description string, marks ...string) string {
	var line strings.Builder
	line.WriteString(name + " — " + title + ": " + description)
	for _, mark := range marks {
		line.WriteString(" (" + mark + ")")
	}
	return line.String()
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
