package nodes_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

func TestTheCheckTakesANameOfThePatternAndRefusesAnyOther(t *testing.T) {
	t.Parallel()
	for name, valid := range map[string]bool{
		"server":      true,
		"my-laptop-2": true,
		"":            false,
		"Server":      false,
		"a--b":        false,
	} {
		if got := nodes.ValidName(name); got != valid {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, valid)
		}
	}
}
