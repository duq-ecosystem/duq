package secrets

import "testing"

// Pipeline: NodesTLS returns tls/nodes
func TestNodesTLS(t *testing.T) {
	t.Parallel()
	if got := NodesTLS().String(); got != "tls/nodes" {
		t.Fatalf("NodesTLS() = %q, want %q", got, "tls/nodes")
	}
}

// Pipeline: OAuthProvider returns oauth-provider/<id> unbound to a single connector
func TestOAuthProvider(t *testing.T) {
	t.Parallel()
	n := OAuthProvider("google")
	if got := n.String(); got != "oauth-provider/google" {
		t.Fatalf("OAuthProvider(\"google\").String() = %q, want %q", got, "oauth-provider/google")
	}
	if id, ok := n.Of(); ok || id != "" {
		t.Fatalf("OAuthProvider(\"google\").Of() = (%q, %v), want (\"\", false)", id, ok)
	}
}
