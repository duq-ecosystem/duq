package connectors

import (
	"path"
	"regexp"
	"strings"
)

// nameLength is the longest name of a connector.
const nameLength = 24

// toolNameLength is the longest name of a tool given to the model.
const toolNameLength = 64

// outsideToolName matches a character a tool's name given to the model does not have.
var outsideToolName = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

// outsideName matches a run of characters a connector's name does not have.
var outsideName = regexp.MustCompile(`[^a-z0-9]+`)

// entryName returns the name of the connector of the registry entry name: the part after its last slash, or, when
// taken reports that name taken, that part, a dash and the part before it.
func entryName(name string, taken func(string) bool) string {
	before, last := path.Split(name)
	if n := connectorName(last); !taken(n) {
		return n
	}
	return connectorName(last + "-" + path.Base(before))
}

// hostName returns the name of the connector of an address whose host is host.
func hostName(host string) string {
	return connectorName(host)
}

// connectorName returns s in lower case with every run of other characters than a-z and 0-9 turned into one dash,
// without dashes at its ends, of at most nameLength characters. The name connectors, which begins the names of the
// managing tools, becomes connectors-mcp.
func connectorName(s string) string {
	name := strings.Trim(outsideName.ReplaceAllString(strings.ToLower(s), "-"), "-")
	name = strings.TrimRight(name[:min(len(name), nameLength)], "-")
	if name == "connectors" {
		return "connectors-mcp"
	}
	return name
}

// toolName returns the name given to the model of the tool of the connector: <connector>_<tool>, every character of
// the tool's name outside a-z, A-Z, 0-9, _ and - turned into _.
func toolName(connector, tool string) string {
	return connector + "_" + outsideToolName.ReplaceAllString(tool, "_")
}
