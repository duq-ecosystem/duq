package secrets

import "testing"

// Pipeline: NodesTLS returns tls/nodes
func TestNodesTLS(t *testing.T) {
	t.Parallel()
	if got := NodesTLS().String(); got != "tls/nodes" {
		t.Fatalf("NodesTLS() = %q, want %q", got, "tls/nodes")
	}
}
