package host

import (
	"slices"
	"testing"
)

func TestTheSwitchIsGivenHomeAndPathAsTheNodeHoldsThem(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		held map[string]string
		want []string
	}{
		"both":    {held: map[string]string{"HOME": "/home/ann", "PATH": "/usr/bin", "DUQ_NODE_KEY": "k"}, want: []string{"HOME=/home/ann", "PATH=/usr/bin"}},
		"no_home": {held: map[string]string{"PATH": "/usr/bin"}, want: []string{"PATH=/usr/bin"}},
		"none":    {held: map[string]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := switchEnvironment(func(key string) (string, bool) {
				value, ok := c.held[key]
				return value, ok
			})
			if !slices.Equal(got, c.want) {
				t.Errorf("switchEnvironment of %v = %q; want %q", c.held, got, c.want)
			}
		})
	}
}

func TestANodeUnderNoServiceManagerIsReadyWithoutANotification(t *testing.T) {
	t.Parallel()
	if err := Readiness("").Ready(t.Context()); err != nil {
		t.Errorf("Ready(ctx) of the empty socket = %v; want nil", err)
	}
}
