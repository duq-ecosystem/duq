package manager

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
		if got, _ := entryNames(c.of); got != c.want {
			t.Errorf("entryNames(%q) = %q, want %q", c.of, got, c.want)
		}
	}
	if _, got := entryNames("io.github.someone/github"); got != "github-io-github-someone" {
		t.Errorf("the second of entryNames = %q, want github-io-github-someone", got)
	}
	for _, c := range []struct{ of, want string }{
		{"mcp.deepwiki.com", "mcp-deepwiki-com"},
		{"connectors", "connectors-mcp"},
		{"refresh", "refresh-mcp"},
		{"remove", "remove-mcp"},
	} {
		if got := connectorName(c.of); got != c.want {
			t.Errorf("connectorName(%q) = %q, want %q", c.of, got, c.want)
		}
	}
}
