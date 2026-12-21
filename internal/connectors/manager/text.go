package manager

import (
	"slices"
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

// compare returns the names of the tools of after that before has not, of those that changed, and of the tools of
// before that after has not.
func compare(before, after []connectors.Tool) (added, changed, gone []string) {
	for _, t := range after {
		j := slices.IndexFunc(before, func(b connectors.Tool) bool { return b.Name == t.Name })
		switch {
		case j < 0:
			added = append(added, t.Name)
		case !unchanged(before[j], t):
			changed = append(changed, t.Name)
		}
	}
	for _, b := range before {
		if !slices.ContainsFunc(after, func(t connectors.Tool) bool { return t.Name == b.Name }) {
			gone = append(gone, b.Name)
		}
	}
	return added, changed, gone
}

// names returns the names joined by commas, or none when there is none.
func names(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, ", ")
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
