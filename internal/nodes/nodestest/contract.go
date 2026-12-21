package nodestest

import (
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

// Contract runs the contract of nodes.Nodes on nodes that newNodes returns with no node connected.
func Contract(t *testing.T, newNodes func(t *testing.T) nodes.Nodes) {
	t.Helper()
	scenarios := []struct {
		name string
		call string
		ask  func(t *testing.T, n nodes.Nodes) error
	}{
		{name: "a_name_without_a_node_is_not_connected", call: `Info("alpha", "0123")`, ask: func(t *testing.T, n nodes.Nodes) error {
			_, err := n.Info(t.Context(), "alpha", "0123")
			return err
		}},
		{name: "a_switch_asked_of_a_name_without_a_node_is_not_connected", call: `SwitchEngine("alpha", "0123", "example")`, ask: func(t *testing.T, n nodes.Nodes) error {
			return n.SwitchEngine(t.Context(), "alpha", "0123", "example")
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			if err := scenario.ask(t, newNodes(t)); !errors.Is(err, nodes.ErrNotConnected) {
				t.Errorf("%s returned the error %v; want %v", scenario.call, err, nodes.ErrNotConnected)
			}
		})
	}
}
