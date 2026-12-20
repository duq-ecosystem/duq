package install

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// offered returns the registered channel adapters that implement the pairing, by name, in the order of their names.
func offered(t *testing.T) ([]string, map[string]*channel.Install) {
	t.Helper()
	var names []string
	setups := map[string]*channel.Install{}
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Pairing != nil {
			names = append(names, name)
			setups[name] = adapter.Pairing
		}
	}
	if len(names) == 0 {
		t.Fatal("no channel adapter implements the pairing")
	}
	return names, setups
}

// menu is a screen that records the options of its menus and chooses the first, and leaves a question that may be
// left empty empty.
type menu struct {
	screen.Screen
	questions []string
	options   [][]screen.Option
}

func (m *menu) Ask(_ context.Context, question screen.Question, _ screen.Check) (string, error) {
	m.questions = append(m.questions, question.Title)
	return "", nil
}

func (m *menu) Choose(_ context.Context, question string, options []screen.Option) (string, error) {
	m.questions = append(m.questions, question)
	m.options = append(m.options, options)
	return options[0].Name, nil
}

// newConfig returns the configuration of an installation without an existing .env, with an empty environment.
func newConfig(s screen.Screen, existing map[string]string) *config {
	o := Options{Screen: s, Env: func(string) (string, bool) { return "", false }}
	return &config{o: o, existing: existing, example: parseEnv(deploy.EnvExample), values: map[string]string{}}
}

func TestTheChannelMenuOffersTheAdaptersThatImplementThePairing(t *testing.T) {
	t.Parallel()
	names, setups := offered(t)
	m := &menu{}
	chosen, err := newConfig(m, map[string]string{}).value(t.Context(), keyDefaultChannel)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.questions) != 1 || m.questions[0] != "Channel" {
		t.Fatalf("the installer asked %q, want the one question Channel", m.questions)
	}
	want := make([]screen.Option, 0, len(names))
	for _, name := range names {
		want = append(want, screen.Option{Name: name, Description: setups[name].Description})
	}
	if !slices.Equal(m.options[0], want) {
		t.Errorf("the menu offers %v, want %v", m.options[0], want)
	}
	if chosen != names[0] {
		t.Errorf("DUQ_DEFAULT_CHANNEL is %q, want the chosen %q", chosen, names[0])
	}
}

func TestTheChannelIsAskedAsALineWithoutATerminal(t *testing.T) {
	t.Parallel()
	names, _ := offered(t)
	var out strings.Builder
	s := screen.Plain(strings.NewReader("1\n"), &out, &out)
	chosen, err := newConfig(s, map[string]string{}).value(t.Context(), keyDefaultChannel)
	if err != nil {
		t.Fatal(err)
	}
	if chosen != names[0] {
		t.Errorf("DUQ_DEFAULT_CHANNEL is %q, want %q", chosen, names[0])
	}
	if !strings.HasPrefix(out.String(), "1) "+names[0]+"\n") || !strings.Contains(out.String(), "Channel [1-") {
		t.Errorf("printed %q, want the numbered channels and the question Channel", out.String())
	}
}

func TestTheCredentialOfTheChosenChannelIsAskedWithItsOwnQuestion(t *testing.T) {
	t.Parallel()
	names, setups := offered(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out strings.Builder
			o := Options{
				Screen: screen.Plain(strings.NewReader(""), &out, &out),
				Env:    func(string) (string, bool) { return "", false },
			}
			var h handed
			err := keepCredential(t.Context(), o, setups[name].Credential, noValue, false, h.keep)
			want := strings.TrimSpace(setups[name].Credential.Prompt)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("the credential ended with %v, want the question %q without an answer", err, want)
			}
			if len(h) != 0 {
				t.Errorf("handed %q without an answer", h)
			}
		})
	}
}

func TestTheClosingLineIsTheChosenChannels(t *testing.T) {
	t.Parallel()
	names, setups := offered(t)
	for _, name := range names {
		got, err := pairingOf(name)
		if err != nil {
			t.Fatal(err)
		}
		if note := closingNote(got, true); note != setups[name].Texts.Written {
			t.Errorf("the closing line of %s after a pairing is %q, want %q", name, note, setups[name].Texts.Written)
		}
	}
}

func TestARunThatPairsNoOneClosesWithoutTheChannelsLine(t *testing.T) {
	t.Parallel()
	names, _ := offered(t)
	for _, name := range names {
		got, err := pairingOf(name)
		if err != nil {
			t.Fatal(err)
		}
		if note := closingNote(got, false); note != "" {
			t.Errorf("the closing line of %s without a pairing is %q, want none", name, note)
		}
	}
}

// testCredential is a credential of a channel of the test, in the variable DUQ_TEST_CREDENTIAL, whose check accepts
// abc and refuses any other answer.
var testCredential = channel.Credential{
	Variable: "DUQ_TEST_CREDENTIAL",
	Title:    "Test credential",
	Prompt:   "Test credential: ",
	Check: func(_ context.Context, answer string, _ func(context.Context, string) (string, error), _ http.RoundTripper) (string, error) {
		if answer != "abc" {
			return "refused", nil
		}
		return "", nil
	},
}

// handed records the credentials handed to duq credential.
type handed []string

func (h *handed) keep(_ context.Context, credential string) error {
	*h = append(*h, credential)
	return nil
}

// noValue is the configuration of tests whose check reads no other variable.
func noValue(_ context.Context, key string) (string, error) {
	return "", errors.New("no variable " + key)
}

func TestTheCredentialOfTheEnvironmentIsHandedToTheStoreWithoutAQuestion(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o := Options{
		Screen: screen.Plain(strings.NewReader(""), &out, &out),
		Env: func(key string) (string, bool) {
			return "xyz", key == "DUQ_TEST_CREDENTIAL"
		},
	}
	var h handed
	if err := keepCredential(t.Context(), o, testCredential, noValue, false, h.keep); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h, handed{"xyz"}) || out.String() != "" {
		t.Errorf("handed %q and printed %q; want the credential of the environment and nothing printed", h, out.String())
	}
}

func TestTheCredentialIsAskedAndTheAcceptedAnswerHandedToTheStore(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o := Options{
		Screen: screen.Plain(strings.NewReader("xyz\nabc\n"), &out, &out),
		Env:    func(string) (string, bool) { return "", false },
	}
	var h handed
	if err := keepCredential(t.Context(), o, testCredential, noValue, false, h.keep); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h, handed{"abc"}) {
		t.Errorf("handed %q, want the accepted answer", h)
	}
	if strings.Count(out.String(), "Test credential: ") != 2 || strings.Count(out.String(), "refused") != 1 {
		t.Errorf("printed %q, want the question twice and the refusal once", out.String())
	}
}

func TestAKeptCredentialIsNotAsked(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o := Options{
		Screen: screen.Plain(strings.NewReader("abc\n"), &out, &out),
		Env:    func(string) (string, bool) { return "", false },
	}
	var h handed
	if err := keepCredential(t.Context(), o, testCredential, noValue, true, h.keep); err != nil {
		t.Fatal(err)
	}
	if len(h) != 0 || out.String() != "" {
		t.Errorf("handed %q and printed %q; want nothing handed and nothing asked", h, out.String())
	}
}

func TestTheCredentialIsHandedToDuqCredentialOnItsStandardInput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd := handOver(t.Context(), Options{Dir: dir}, "abc")
	want := []string{"docker", "compose", "--project-directory", dir, "--progress", "quiet", "run", "--rm", "-T", "duq", "credential"}
	if !slices.Equal(cmd.Args, want) {
		t.Errorf("the command is %q, want %q", cmd.Args, want)
	}
	input, err := io.ReadAll(cmd.Stdin)
	if err != nil || string(input) != "abc" {
		t.Errorf("its standard input is %q, %v; want %q", input, err, "abc")
	}
}

func TestTheNodesKeyIsGivenToDuqNodeOnItsStandardInput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd := giveNodeKey(t.Context(), Options{Dir: dir}, "alpha", "0123")
	want := []string{"docker", "compose", "--project-directory", dir, "--progress", "quiet", "run", "--rm", "-T", "duq", "node", "--name", "alpha"}
	if !slices.Equal(cmd.Args, want) {
		t.Errorf("the command is %q, want %q", cmd.Args, want)
	}
	input, err := io.ReadAll(cmd.Stdin)
	if err != nil || string(input) != "0123" {
		t.Errorf("its standard input is %q, %v; want %q", input, err, "0123")
	}
}
