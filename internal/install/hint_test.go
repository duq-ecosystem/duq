package install

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// hints is a screen that counts the hint lines it is asked for and shows nothing.
type hints struct {
	screen.Screen
	asked int
}

func (h *hints) LinkHint() error {
	h.asked++
	return nil
}

func TestTheHintPrecedesTheSignInOfAnEngineWithALink(t *testing.T) {
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		s := &hints{}
		if err := linkHint(s, adapter); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]int{true: 1, false: 0}[adapter.Setup.Link]; s.asked != want {
			t.Errorf("%s: the hint was asked for %d times, want %d", name, s.asked, want)
		}
	}
}
