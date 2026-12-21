package manager_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
)

// run runs the command of the manager named name with the words and returns the text it replied.
func run(t *testing.T, m *manager.Manager, name, words string) string {
	t.Helper()
	commands := m.Commands()
	i := slices.IndexFunc(commands, func(c command.Command) bool { return c.Name() == name })
	if i < 0 {
		t.Fatalf("the manager has no command %s", name)
	}
	var replied []string
	err := commands[i].Run(t.Context(), command.Call{ID: "example:1", Words: strings.Fields(words),
		Reply: func(_ context.Context, r command.Reply) error {
			replied = append(replied, r.Text)
			return nil
		}})
	if err != nil || len(replied) != 1 {
		t.Fatalf("/%s %s replied %q with %v, want one reply", name, words, replied, err)
	}
	return replied[0]
}

func TestTheCommandsMapToTheActions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://example.org/mcp", connectorstest.Server{Tools: definitions("find")})
	f.keep(t, "a", connectors.Asks, "x")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("x")})
	for _, c := range []struct {
		command string
		words   string
		want    string
	}{
		{"connect", "", shippedLines},
		{"connect", "some words", shippedLines},
		{"connect", "https://example.org/mcp", "example.org is connected as example-org with 1 tools: find.\nEvery tool asks the owner before it runs."},
		{"connectors", "refresh a", "Title of a: new none; changed none; gone none."},
		{"connectors", "a x free", "Title of a: 1 tools set to free."},
		{"connectors", "a off", "Title of a: 1 tools set to off."},
		{"connectors", "remove a", "Title of a is removed."},
		{"key", "a b", "Nothing asks for a key."},
	} {
		got := run(t, f.manager, c.command, c.words)
		if got != c.want {
			t.Fatalf("/%s %s returned %q, want %q", c.command, c.words, got, c.want)
		}
	}
}

func TestAnUnknownFormGetsTheUsage(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	usage := run(t, f.manager, "connectors", "a b c d")
	key := run(t, f.manager, "key", "a")

	if lines := strings.Split(usage, "\n"); len(lines) != 5 || !strings.HasPrefix(lines[0], "/connectors — ") {
		t.Fatalf("/connectors a b c d returned %q, want the usage of its five forms", usage)
	}
	if key != "/key <name> <key> — give a server the key it waits for" {
		t.Fatalf("/key a returned %q, want its usage", key)
	}
}
