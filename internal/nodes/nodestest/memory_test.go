package nodestest_test

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

func TestMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	nodestest.Contract(t, func(*testing.T) nodes.Nodes { return nodestest.New() })
}

func TestMemoryRecordsTheRequestIdentifiersOfInformationAndSwitches(t *testing.T) {
	t.Parallel()
	m := nodestest.New()
	m.Hold("alpha", "R")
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
