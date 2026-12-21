package install

import (
	"context"
	"os/exec"
)

// giveNodeKey returns the command that gives key, the key of the node named name, to duq node in the core's container,
// on its standard input; the core keeps its hash.
func giveNodeKey(ctx context.Context, o Options, name, key string) *exec.Cmd {
	return inCore(ctx, o, key, "node", "--name", name)
}
