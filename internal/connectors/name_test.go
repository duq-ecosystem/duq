package connectors

import "testing"

func TestTheNameOfARegistryEntryOrAnAddress(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ of, want string }{
		{"io.github.upstash/context7", "context7"},
		{"com.example/My_Docs.Server", "my-docs-server"},
		{"io.example/--Weather--", "weather"},
		{"io.example/a-very-long-server-name-of-docs", "a-very-long-server-name"},
		{"io.example/abcdefghijklmnopqrstuvw-xyz", "abcdefghijklmnopqrstuvw"},
	} {
		if got := entryName(c.of, func(string) bool { return false }); got != c.want {
			t.Errorf("entryName(%q) = %q, want %q", c.of, got, c.want)
		}
	}
	if got := entryName("io.github.someone/github", func(name string) bool { return name == "github" }); got != "github-io-github-someone" {
		t.Errorf("entryName of a taken name = %q, want github-io-github-someone", got)
	}
	if got := connectorName("mcp.deepwiki.com"); got != "mcp-deepwiki-com" {
		t.Errorf("connectorName of a host = %q, want mcp-deepwiki-com", got)
	}
}
