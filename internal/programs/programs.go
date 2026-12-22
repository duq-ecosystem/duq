// Package programs holds what the programs duq and duq-node and the installer that starts them agree on: the names
// of the commands the installer runs, their flags, the exit statuses it reads and the paths of the core it asks.
package programs

// The commands of duq and duq-node that the installer runs.
const (
	Credential = "credential"
	Pair       = "pair"
	Login      = "login"
	Node       = "node"
	Install    = "install"
	Switch     = "switch"
)

// The flags of those commands: --status of a command that answers a fact Duq itself keeps and asks no system outside
// it, --accepted of a command that asks the system outside Duq whether it accepts what is kept, --name of the node
// whose key duq node keeps, and --env-file of duq-node install.
const (
	StatusFlag   = "status"
	AcceptedFlag = "accepted"
	NameFlag     = "name"
	EnvFileFlag  = "env-file"
)

// The exit statuses of a command: StatusNo of a --status that answers no, and StatusInterrupted of a command that
// SIGINT or SIGTERM stopped, or whose owner pressed Ctrl-C.
const (
	StatusNo          = 3
	StatusInterrupted = 130
)

// HealthPath is the path of the core's health check.
const HealthPath = "/health"

// NodePath returns the path of the core's lookup of the node name.
func NodePath(name string) string { return "/nodes/" + name }
