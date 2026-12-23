package secrets

import "testing"

// Pipeline: NodesTLS returns tls/nodes
func TestNodesTLS(t *testing.T) {
	t.Parallel()
	if got := NodesTLS().String(); got != "tls/nodes" {
		t.Fatalf("NodesTLS() = %q, want %q", got, "tls/nodes")
	}
}

func TestIsolatedNames(t *testing.T) {
	t.Parallel()
	if got := IsolatedKey("demo").String(); got != "isolated/demo" {
		t.Fatalf("IsolatedKey() = %q, want %q", got, "isolated/demo")
	}
	if got := IsolatedProvider("deepinfra").String(); got != "isolated-provider/deepinfra" {
		t.Fatalf("IsolatedProvider() = %q, want %q", got, "isolated-provider/deepinfra")
	}
}
