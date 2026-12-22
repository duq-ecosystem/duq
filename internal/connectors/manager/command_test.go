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
		t.Fatalf("Commands() has no command %s; want one", name)
	}
	var replied []string
	err := commands[i].Run(t.Context(), command.Call{ID: "example:1", Words: strings.Fields(words),
		Reply: func(_ context.Context, r command.Reply) {
			replied = append(replied, r.Text)
		}})
	if err != nil || len(replied) != 1 {
		t.Fatalf("/%s %s replied %q, %v; want one reply, nil", name, words, replied, err)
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
		{command: "connect", words: "", want: shippedLines},
		{command: "connect", words: "some words", want: shippedLines},
		{command: "connect", words: "https://example.org/mcp", want: "example.org is connected as example-org with 1 tool: find.\nEvery tool asks the owner before it runs."},
		{command: "connectors", words: "refresh a", want: "Title of a: new none; changed none; gone none."},
		{command: "connectors", words: "a x free", want: "Title of a: 1 tool set to free."},
		{command: "connectors", words: "a off", want: "Title of a: 1 tool set to off."},
		{command: "connectors", words: "remove a", want: "Title of a is removed."},
		{command: "key", words: "a b", want: "Nothing asks for a key."},
	} {
		got := run(t, f.manager, c.command, c.words)
		if got != c.want {
			t.Fatalf("/%s %s replied %q; want %q", c.command, c.words, got, c.want)
		}
	}
}

func TestAnUnknownFormGetsTheUsage(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	usage := run(t, f.manager, "connectors", "a b c d")
	key := run(t, f.manager, "key", "a")
	f.waiting(t, "", token)

	if lines := strings.Split(usage, "\n"); len(lines) != 5 || !strings.HasPrefix(lines[0], "/connectors — ") {
		t.Errorf("/connectors a b c d replied %q; want the usage of its five forms, the first line beginning /connectors — ", usage)
	}
	if key != "/key <name> <key> — give a server the key it waits for" {
		t.Errorf("/key a replied %q; want %q", key, "/key <name> <key> — give a server the key it waits for")
	}
	// A key is one word: one of several words, or broken by a line break, is a form /key does not know, and nothing
	// of it is kept.
	for _, words := range []string{"srv abc def", "srv abc\ndef"} {
		if got := run(t, f.manager, "key", words); got != key {
			t.Errorf("/key %s replied %q; want the usage %q", words, got, key)
		}
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); err == nil {
		t.Errorf("Get(%q) of the secrets = %q, nil; want no key kept", "connector/srv", secret)
	}
}
