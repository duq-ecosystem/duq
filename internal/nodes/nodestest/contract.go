package nodestest

import (
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

// Contract runs the contract of nodes.Nodes on nodes that newNodes returns with no node connected.
func Contract(t *testing.T, newNodes func(t *testing.T) nodes.Nodes) {
	t.Helper()
	t.Run("a name without a node is not connected", func(t *testing.T) {
		t.Parallel()
		info, err := newNodes(t).Info(t.Context(), "alpha", "0123")
		if !errors.Is(err, nodes.ErrNotConnected) {
			t.Errorf("Info of a name without a node returns %+v, %v; want ErrNotConnected", info, err)
		}
	})
	t.Run("a switch asked of a name without a node is not connected", func(t *testing.T) {
		t.Parallel()
		if err := newNodes(t).SwitchEngine(t.Context(), "alpha", "0123", "claude"); !errors.Is(err, nodes.ErrNotConnected) {
			t.Errorf("SwitchEngine of a name without a node returns %v; want ErrNotConnected", err)
		}
	})
}
