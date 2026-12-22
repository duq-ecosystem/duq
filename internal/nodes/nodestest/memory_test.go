package nodestest_test

import (
	"slices"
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

func TestMemoryRecordsTheRequestIdentifiersOfInformationAndSwitches(t *testing.T) {
	t.Parallel()
	m := nodestest.New()
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	m.Connect(alpha, nodestest.Peer{Version: "R"})
	if _, err := m.Info(t.Context(), "alpha", "1"); err != nil {
		t.Errorf("Info(%q, %q) = %v; want nil", "alpha", "1", err)
	}
	if err := m.SwitchEngine(t.Context(), "alpha", "2", "two"); err != nil {
		t.Errorf("SwitchEngine(%q, %q, %q) = %v; want nil", "alpha", "2", "two", err)
	}
	if asked := m.Asked("alpha"); !slices.Equal(asked, []string{"1", "2"}) {
		t.Errorf("Asked(%q) = %v; want %v", "alpha", asked, []string{"1", "2"})
	}
}
