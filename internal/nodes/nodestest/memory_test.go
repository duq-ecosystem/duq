package nodestest_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

func TestMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	nodestest.Contract(t, func(*testing.T) (nodes.Nodes, func(nodes.Name, nodestest.Peer) func()) {
		m := nodestest.New()
		return m, m.Connect
	})
}
