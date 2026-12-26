// Package programs holds what the programs duq and duq-node and the installer that starts them agree on: the names
// of the commands the installer runs, their flags, the exit statuses it reads, the line an error is told on and the paths of the
// core it asks.
package programs

import (
	"fmt"
	"io"
	"strings"
)

// TellError writes the error that ends the program name to w, its standard error, as the one line `<name>: <error>`.
// An error may span several lines, as the database driver's does: each run of its white space is told as one space.
func TellError(w io.Writer, name string, err error) {
	fmt.Fprintf(w, "%s: %s\n", name, strings.Join(strings.Fields(err.Error()), " ")) //nolint:errcheck // the standard error is the last place an error is told
}

// The commands of duq and duq-node that the installer runs.
const (
	Credential = "credential"
	Pair       = "pair"
	Login      = "login"
	Node       = "node"
	Nest       = "nest"
	Install    = "install"
	Switch     = "switch"
	Upgrade    = "upgrade"
	Uninstall  = "uninstall"
	Eval       = "eval"
)

// The flags of those commands: --status of a command that answers a fact Duq itself keeps and asks no system outside
// it, --accepted of a command that asks the system outside Duq whether it accepts what is kept, --name of the node
// whose key duq node keeps, and --env-file of duq-node install.
const (
	StatusFlag    = "status"
	AcceptedFlag  = "accepted"
	NameFlag      = "name"
	TitleFlag     = "title"
	TLSPinFlag    = "tls-pin"
	EnvFileFlag   = "env-file"
	UserFlag      = "user"
	InviteFlag    = "invite"
	RemoveFlag    = "remove"
	KeyFlag       = "key"
	WindowsFlag   = "windows"
	AndroidFlag   = "android"
	SuperviseFlag = "supervise"
	JSONFlag      = "json"
)

// The exit statuses of a command: StatusNo of a --status that answers no, and StatusInterrupted of a command that
// SIGINT or SIGTERM stopped, or whose owner pressed Ctrl-C.
const (
	StatusNo          = 3
	StatusInterrupted = 130
)

// HealthPath is the path of the core's health check.
const HealthPath = "/health"

// NestPath is the path of the core's lookup of the server's nest.
const NestPath = "/nest"

// NodePath returns the path of the core's lookup of the node name.
func NodePath(name string) string { return "/nodes/" + name }
