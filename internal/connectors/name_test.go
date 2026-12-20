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
		if got := entryName(c.of); got != c.want {
			t.Errorf("entryName(%q) = %q, want %q", c.of, got, c.want)
		}
	}
	if got := hostName("mcp.deepwiki.com"); got != "mcp-deepwiki-com" {
		t.Errorf("hostName = %q, want mcp-deepwiki-com", got)
	}
}

func TestTheQualifiedNameOfARegistryEntry(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ of, want string }{
		{"io.github.someone/github", "github-io-github-someone"},
		{"io.github.upstash/context7", "context7-io-github-upsta"},
	} {
		if got := qualifiedName(c.of); got != c.want {
			t.Errorf("qualifiedName(%q) = %q, want %q", c.of, got, c.want)
		}
	}
}
