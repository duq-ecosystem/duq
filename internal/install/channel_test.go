package install

import (
	"context"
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

// menu is a screen that records the options of its menus and chooses the first.
type menu struct {
	screen.Screen
	questions []string
	options   [][]screen.Option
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
	names, setups := offered(t)
	m := &menu{}
	chosen, err := newConfig(m, map[string]string{}).value(t.Context(), keyDefaultChannel)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.questions) != 1 || m.questions[0] != "Channel" {
		t.Fatalf("the installer asked %q, want the one question Channel", m.questions)
	}
	var want []screen.Option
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
	names, setups := offered(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			c := newConfig(screen.Plain(strings.NewReader(""), &out, &out), map[string]string{keyDefaultChannel: name})
			_, err := c.value(t.Context(), setups[name].Credential.Variable)
			want := strings.TrimSpace(setups[name].Credential.Prompt)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("the credential ended with %v, want the question %q without an answer", err, want)
			}
			for _, other := range names {
				if other == name {
					continue
				}
				variable := setups[other].Credential.Variable
				got, err := c.value(t.Context(), variable)
				if err != nil || got != c.example[variable] {
					t.Errorf("%s is %q, %v, want its value of .env.example", variable, got, err)
				}
			}
		})
	}
}

func TestTheClosingLineIsTheChosenChannels(t *testing.T) {
	names, setups := offered(t)
	for _, name := range names {
		got, err := pairingOf(name)
		if err != nil {
			t.Fatal(err)
		}
		if got.Texts.Written != setups[name].Texts.Written {
			t.Errorf("the closing line of %s is %q, want %q", name, got.Texts.Written, setups[name].Texts.Written)
		}
	}
}
