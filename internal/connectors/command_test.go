package connectors_test

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

func TestTheCommandsMapToTheActions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.connectAllFeaturedBut(t)
	f.serve("example.org", sdkTool("find", "Finds"))
	f.keep(t, "a", connectors.Asks, "x")
	f.serve("a.test", sdkTool("x", "Does x"))
	for _, c := range []struct {
		command string
		words   string
		want    string
	}{
		{"connect", "", `Nothing found for "".`},
		{"connect", "some words", `Nothing found for "some words".`},
		{"connect", "https://example.org/mcp", "example.org is connected as example-org with 1 tools: find.\nEvery tool asks the owner before it runs."},
		{"connectors", "refresh a", "Title of a: new none; changed none; gone none."},
		{"connectors", "a x free", "Title of a: 1 tools set to free."},
		{"connectors", "a off", "Title of a: 1 tools set to off."},
		{"connectors", "remove a", "Title of a is removed."},
		{"key", "a b", "Nothing asks for a key."},
	} {
		got := must(t)(f.manager.Command(t.Context(), c.command, strings.Fields(c.words)))
		if got != c.want {
			t.Fatalf("/%s %s returned %q, want %q", c.command, c.words, got, c.want)
		}
	}
}

func TestAnUnknownFormGetsTheUsage(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	usage := must(t)(f.manager.Command(t.Context(), "connectors", strings.Fields("a b c d")))
	key := must(t)(f.manager.Command(t.Context(), "key", strings.Fields("a")))

	if lines := strings.Split(usage, "\n"); len(lines) != 5 || !strings.HasPrefix(lines[0], "/connectors — ") {
		t.Fatalf("/connectors a b c d returned %q, want the usage of its five forms", usage)
	}
	if key != "/key <name> <key> — give a server the key it waits for" {
		t.Fatalf("/key a returned %q, want its usage", key)
	}
}
