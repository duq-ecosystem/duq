package connectors

import (
	"regexp"
	"strings"
)

// nameLength is the longest name of a connector.
const nameLength = 24

// outsideName matches a run of characters a connector's name does not have.
var outsideName = regexp.MustCompile(`[^a-z0-9]+`)

// entryName returns the name of the connector of the registry entry name: the part after its last slash.
func entryName(name string) string {
	return connectorName(name[strings.LastIndex(name, "/")+1:])
}

// hostName returns the name of the connector of an address whose host is host.
func hostName(host string) string {
	return connectorName(host)
}

// connectorName returns s in lower case with every run of other characters than a-z and 0-9 turned into one dash,
// without dashes at its ends, of at most nameLength characters.
func connectorName(s string) string {
	name := strings.Trim(outsideName.ReplaceAllString(strings.ToLower(s), "-"), "-")
	return strings.TrimRight(name[:min(len(name), nameLength)], "-")
}
