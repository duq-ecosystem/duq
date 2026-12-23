package manager

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// nameLength is the longest name of a connector.
const nameLength = 24

// toolNameLength is the longest name of a tool given to the model.
const toolNameLength = 64

// outsideToolName matches a character a tool's name given to the model does not have.
var outsideToolName = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

// outsideName matches a run of characters a connector's name does not have.
var outsideName = regexp.MustCompile(`[^a-z0-9]+`)

// entryNames returns the name of the connector of the registry entry name, the part after its last slash, and the
// name it takes when that one is taken: that part, a dash and the part before it.
func entryNames(name string) (first, second string) {
	before, last := path.Split(name)
	return connectorName(last), connectorName(last + "-" + path.Base(before))
}

// The reserved names of a connector: managingPrefix, which names the command /connectors and begins the names of the
// managing tools, and the words of /connectors.
const (
	managingPrefix = "connectors"
	wordRemove     = "remove"
)

// connectorName returns s in lower case with every run of other characters than a-z and 0-9 turned into one dash,
// without dashes at its ends, of at most nameLength characters. A reserved name gets -mcp after it.
func connectorName(s string) string {
	name := strings.Trim(outsideName.ReplaceAllString(strings.ToLower(s), "-"), "-")
	name = strings.TrimRight(name[:min(len(name), nameLength)], "-")
	if slices.Contains([]string{managingPrefix, wordRemove}, name) {
		return name + "-mcp"
	}
	return name
}

// toolName returns the name given to the model of the tool of the connector: <connector>_<tool>, every character of
// the tool's name outside a-z, A-Z, 0-9, _ and - turned into _.
func toolName(connector, tool string) string {
	return connector + tools.GroupSeparator + outsideToolName.ReplaceAllString(tool, "_")
}
