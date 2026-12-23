package manager_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// named returns the command of the manager named name.
func named(t *testing.T, m *manager.Manager, name string) command.Command {
	t.Helper()
	commands := m.Commands()
	i := slices.IndexFunc(commands, func(c command.Command) bool { return c.Name() == name })
	if i < 0 {
		t.Fatalf("Commands() has no command %s; want one", name)
	}
	return commands[i]
}

// called calls the command c as the application does: a keeper is given the words first and run with the words it
// returned. It returns the words the journal is given and the texts the command replied.
func called(t *testing.T, c command.Command, words []string) (journaled, replied []string, err error) {
	t.Helper()
	if keeper, ok := c.(command.Keeper); ok {
		if words, err = keeper.Keep(t.Context(), words); err != nil {
			return words, nil, err
		}
	}
	err = c.Run(t.Context(), command.Call{ID: "example:1", Words: words, Reply: func(_ context.Context, r command.Reply) {
		replied = append(replied, r.Text)
	}})
	return words, replied, err
}

// run runs the command of the manager named name with the words and returns the text it replied.
func run(t *testing.T, m *manager.Manager, name, words string) string {
	t.Helper()
	_, replied, err := called(t, named(t, m, name), strings.Fields(words))
	if err != nil || len(replied) != 1 {
		t.Fatalf("/%s %s replied %q, %v; want one reply, nil", name, words, replied, err)
	}
	return replied[0]
}

// giveKey gives the server name the key by the command key of m, and returns the text the command replied or its
// error.
func giveKey(t *testing.T, m *manager.Manager, name, key string) (string, error) {
	t.Helper()
	_, replied, err := called(t, named(t, m, "key"), []string{name, key})
	return strings.Join(replied, "\n"), err
}

// Pipeline: The commands map to the actions.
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
		// Pipeline: The text of a connection of one tool counts it as one.
		{command: "connect", words: "https://example.org/mcp", want: "example.org is connected as example-org with 1 tool: find.\nEvery tool asks the owner before it runs."},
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

// Pipeline: An unknown form gets the usage.
func TestAnUnknownFormGetsTheUsage(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const keyUsage = "/key <name> <key> — give a server the key it waits for\n" +
		"/key <name> <value> <key> — give a server a value it takes, by the name of the value"

	usage := run(t, f.manager, "connectors", "a b c d")
	f.waiting(t, "", token)

	if lines := strings.Split(usage, "\n"); len(lines) != 4 || !strings.HasPrefix(lines[0], "/connectors — ") || strings.Contains(usage, "again") {
		t.Errorf("/connectors a b c d replied %q; want the usage of its four forms, none of which reads a server again, the first line beginning /connectors — ", usage)
	}
	// A call without a key is a form /key does not know, and nothing of it is kept.
	for _, words := range []string{"", "srv"} {
		journaled, replied, err := called(t, named(t, f.manager, "key"), strings.Fields(words))
		if err != nil || len(journaled) != 0 || !slices.Equal(replied, []string{keyUsage}) {
			t.Errorf("/key %q gave the journal %q and replied %q, %v; want no word, %q and nil", words, journaled, replied, err, keyUsage)
		}
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); err == nil {
		t.Errorf("Get(%q) of the secrets = %q, nil; want no key kept", "connector/srv", secret)
	}
}

func TestPipelineTheKeyIsKeptWhenTheMessageIsHandedOver(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Headers: []connectors.Header{
		{Name: "Authorization", Description: "The key", Required: true},
	}})
	keeper, ok := named(t, f.manager, "key").(command.Keeper)
	if !ok {
		t.Fatal("the command key is no command.Keeper; want one")
	}

	journaled, err := keeper.Keep(t.Context(), []string{"srv", "abc"})

	if want := []string{"srv", f.kept(t, "srv").ID}; err != nil || !slices.Equal(journaled, want) {
		t.Errorf("Keep(srv, abc) = %q, %v; want %q, nil", journaled, err, want)
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); err != nil || secret != `{"Authorization":"abc"}` {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", "connector/srv", secret, err, `{"Authorization":"abc"}`)
	}
	if asked := f.servers.Requests("https://srv.test/mcp"); len(asked) != 0 {
		t.Errorf("the server was asked %+v; want nothing asked before the command is run", asked)
	}
}

func TestPipelineAKeyOfSeveralWordsIsKeptWhole(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Headers: []connectors.Header{
		{Name: "Authorization", Description: "The key", Required: true},
	}})

	journaled, replied, err := called(t, named(t, f.manager, "key"), []string{"srv", "Bearer", "abc", "def"})

	if want := []string{"srv", f.kept(t, "srv").ID}; err != nil || !slices.Equal(journaled, want) {
		t.Errorf("/key srv Bearer abc def gave the journal %q, %v; want %q, nil", journaled, err, want)
	}
	if len(replied) != 1 || !strings.HasPrefix(replied[0], "Srv is connected as srv with 1 tool: find.") {
		t.Errorf("/key srv Bearer abc def replied %q; want the text of the connection", replied)
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); err != nil || secret != `{"Authorization":"Bearer abc def"}` {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", "connector/srv", secret, err, `{"Authorization":"Bearer abc def"}`)
	}
}

func TestPipelineAKeyNothingWaitsForIsNotKept(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "find")

	for _, name := range []string{"srv", "other"} {
		journaled, replied, err := called(t, named(t, f.manager, "key"), []string{name, "abc"})
		if err != nil || !slices.Equal(journaled, []string{name}) || !slices.Equal(replied, []string{"Nothing asks for a key."}) {
			t.Errorf("/key %s abc gave the journal %q and replied %q, %v; want %q, %q and nil", name, journaled, replied, err, name, "Nothing asks for a key.")
		}
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %v", f.key(t, "srv"), secret, err, secrets.ErrNotFound)
	}
}

func TestPipelineAKeyWhoseCommandIsRunAgainGoesOnWithTheConnection(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Headers: []connectors.Header{token}})
	key := named(t, f.manager, "key")
	journaled, first, err := called(t, key, []string{"srv", "abc"})
	if err != nil {
		t.Fatal(err)
	}
	var second []string

	err = key.Run(t.Context(), command.Call{ID: "example:1", Words: journaled, Reply: func(_ context.Context, r command.Reply) {
		second = append(second, r.Text)
	}})

	if len(first) != 1 || !strings.HasPrefix(first[0], "Srv is connected as srv with 1 tool: find.") || err != nil || !slices.Equal(second, []string{"Srv is already connected."}) {
		t.Errorf("the first run replied %q and the second %q, %v; want the text of the connection, then %q and nil", first, second, err, "Srv is already connected.")
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); err != nil || secret != `{"Authorization":"Bearer abc"}` {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", "connector/srv", secret, err, `{"Authorization":"Bearer abc"}`)
	}
}
