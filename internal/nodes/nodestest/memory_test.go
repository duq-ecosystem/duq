package nodestest_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

func TestMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	nodestest.Run(t, func(*testing.T) nodes.Nodes { return nodestest.NewMemory() })
}
