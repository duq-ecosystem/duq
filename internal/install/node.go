package install

import (
	"context"
	"os/exec"
	"strings"
)

// giveNodeKey returns the command that gives key, the key of the node named name, to duq node in the core's container,
// on its standard input; the core keeps its hash.
func giveNodeKey(ctx context.Context, o Options, name, key string) *exec.Cmd {
	cmd := command(ctx, o, quiet(o.Dir, "run", "--rm", "-T", "duq", "node", "--name", name))
	cmd.Stdin = strings.NewReader(key)
	return cmd
}
