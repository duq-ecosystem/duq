package host

import "testing"

func TestANodeUnderNoServiceManagerIsReadyWithoutANotification(t *testing.T) {
	t.Parallel()
	if err := Readiness("").Ready(t.Context()); err != nil {
		t.Errorf("Ready(ctx) of the empty socket = %v; want nil", err)
	}
}
