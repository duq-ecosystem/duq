package install_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
)

func TestTheChannelMenuOffersTheAdaptersThatImplementThePairing(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, _ := installer(t, nil, map[string]string{"DUQ_ENGINE": provider, credential: "abc"}, "1\n\n", &out)
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "1) chat\nChannel [1-1]: ") {
		t.Errorf("printed %q, want the menu of chat alone", out.String())
	}
	if got := env(t, o.Dir)["DUQ_DEFAULT_CHANNEL"]; got != chat {
		t.Errorf("DUQ_DEFAULT_CHANNEL is %q, want %q", got, chat)
	}
}

func TestTheKeysAreGeneratedOnceAndKept(t *testing.T) {
	t.Parallel()
	o, _ := installer(t, nil, map[string]string{"DUQ_ENGINE": provider, "DUQ_DEFAULT_CHANNEL": chat}, "\n", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	first := env(t, o.Dir)
	for key, digits := range map[string]string{"DUQ_POSTGRES_PASSWORD": "32", "DUQ_STORE_KEY": "64", "DUQ_NODE_KEY": "64"} {
		if !regexp.MustCompile(`^[0-9a-f]{` + digits + `}$`).MatchString(first[key]) {
			t.Errorf("%s is %q, want %s hexadecimal digits", key, first[key], digits)
		}
	}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if second := env(t, o.Dir); second["DUQ_STORE_KEY"] != first["DUQ_STORE_KEY"] || second["DUQ_NODE_KEY"] != first["DUQ_NODE_KEY"] {
		t.Errorf("the second run wrote the keys %q and %q, want the first %q and %q", second["DUQ_STORE_KEY"],
			second["DUQ_NODE_KEY"], first["DUQ_STORE_KEY"], first["DUQ_NODE_KEY"])
	}
}

func TestTheCredentialIsHandedOnTheStandardInputAndWrittenNowhere(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), map[string]string{credential: "xyz-secret"}, "", &strings.Builder{})
	s.status = map[string]install.ExitError{"credential --status": 1}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	handed := slices.Index(s.calls, call{kind: "core", args: "credential", stdin: "xyz-secret"})
	for _, c := range s.calls {
		if strings.Contains(c.args, "xyz-secret") {
			t.Errorf("the command %q names the credential", c.args)
		}
	}
	for key, value := range env(t, o.Dir) {
		if key == credential || value == "xyz-secret" {
			t.Errorf(".env holds the credential as %s", key)
		}
	}
	if handed < 0 {
		t.Errorf("the credential was not handed to duq credential on its standard input: %v", s.calls)
	}
}

func TestTheCredentialIsAskedUntilTheChannelAcceptsIt(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, installation(provider), nil, "\nxyz\nabc\n", &out)
	s.status = map[string]install.ExitError{"credential --status": 1}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.calls, call{kind: "core", args: "credential", stdin: "abc"}) {
		t.Errorf("the accepted answer was not handed to duq credential: %v", s.calls)
	}
	if strings.Count(out.String(), "Chat token: ") != 2 || strings.Count(out.String(), "refused") != 1 {
		t.Errorf("printed %q, want the question twice and the refusal once", out.String())
	}
}

func TestAKeptCredentialIsNotAsked(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, installation(provider), nil, "", &out)
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "Chat token") || slices.ContainsFunc(s.calls, func(c call) bool { return c.args == "credential" }) {
		t.Errorf("printed %q and ran %v; want no question and no credential handed", out.String(), s.calls)
	}
}

func TestTheNodesKeyIsGivenOnTheStandardInput(t *testing.T) {
	t.Parallel()
	existing := installation(provider)
	o, s := installer(t, existing, nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.calls, call{kind: "core", args: "node --name server", stdin: existing["DUQ_NODE_KEY"]}) {
		t.Errorf("the node's key was not given to duq node on its standard input: %v", s.calls)
	}
}

func TestAnInstallationWithoutAnOwnerPairsOneAndClosesWithTheChannelsLine(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, installation(provider), nil, "", &out)
	s.status = map[string]install.ExitError{"pair --status": 1}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.calls, call{kind: "compose", args: "--progress quiet run --rm -T duq pair"}) {
		t.Errorf("the owner was not paired: %v", s.calls)
	}
	if !strings.HasSuffix(out.String(), "Duq is installed.\n") {
		t.Errorf("printed %q, want the closing line last", out.String())
	}
}

func TestAPairedInstallationPairsNoOne(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(s.calls, func(c call) bool { return strings.HasSuffix(c.args, "duq pair") }) {
		t.Errorf("a paired installation was paired again: %v", s.calls)
	}
}

func TestADialogueOnATerminalHasATerminalOfItsKind(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), nil, "", &strings.Builder{})
	o.Terminal = true
	s.status = map[string]install.ExitError{"login --status": 1}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.calls, call{kind: "compose", args: "--progress quiet run --rm -e TERM duq login"}) {
		t.Errorf("the sign-in did not run with the terminal's kind: %v", s.calls)
	}
}

func TestADialogueTheOwnerInterruptedEndsTheInstaller(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), nil, "", &strings.Builder{})
	s.status = map[string]install.ExitError{"pair --status": 1, "duq pair": 130}
	if err := install.Run(t.Context(), o); !errors.Is(err, install.ErrDialogueInterrupted) {
		t.Errorf("the installer ended with %v, want ErrDialogueInterrupted", err)
	}
}

func TestAStatusThatIsNeitherYesNorNoEndsTheInstaller(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), nil, "", &strings.Builder{})
	s.status = map[string]install.ExitError{"login --status": 2}
	err := install.Run(t.Context(), o)
	if !errors.Is(err, install.ExitError(2)) || slices.ContainsFunc(s.calls, func(c call) bool { return c.args == "up -d --wait" }) {
		t.Errorf("the installer ended with %v after %v, want the status 2 before the start", err, s.calls)
	}
}

func TestTheEngineIsSignedInInTheServiceThatRunsIt(t *testing.T) {
	t.Parallel()
	for name, service := range map[string]string{provider: "duq", withRuntime: "engine"} {
		o, s := installer(t, installation(name), nil, "", &strings.Builder{})
		s.status = map[string]install.ExitError{"login --status": 1}
		if err := install.Run(t.Context(), o); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(s.calls, call{kind: "compose", args: "--progress quiet run --rm -T " + service + " login"}) {
			t.Errorf("the engine %s was not signed in in the service %s: %v", name, service, s.calls)
		}
	}
}

func TestTheStartOfAnEngineWithoutARuntimeRemovesTheRuntimesServiceFirst(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	removed := slices.Index(s.calls, call{kind: "compose", args: "--profile runtime rm --stop --force engine"})
	started := slices.Index(s.calls, call{kind: "compose", args: "up -d --wait"})
	if removed < 0 || started < removed {
		t.Errorf("the commands are %v, want the runtime's service removed before the start", s.calls)
	}
}

func TestTheRuntimeOfAnEngineIsInstalledWhereItIsMissing(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(withRuntime), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	values := env(t, o.Dir)
	if values["DUQ_ENGINE_RUNTIME"] != s.runtimePath || values["COMPOSE_PROFILES"] != "runtime" ||
		!slices.Contains(s.calls, call{kind: "shell", args: "install the runtime"}) {
		t.Errorf("DUQ_ENGINE_RUNTIME is %q, COMPOSE_PROFILES %q after %v; want the installed %q and runtime",
			values["DUQ_ENGINE_RUNTIME"], values["COMPOSE_PROFILES"], s.calls, s.runtimePath)
	}
}

func TestAnEngineWithoutARuntimeHasNone(t *testing.T) {
	t.Parallel()
	o, s := installer(t, with(installation(provider), "COMPOSE_PROFILES", "stale"), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	values := env(t, o.Dir)
	if values["DUQ_ENGINE_RUNTIME"] != "/dev/null" || values["COMPOSE_PROFILES"] != "" ||
		slices.ContainsFunc(s.calls, func(c call) bool { return c.kind == "shell" }) {
		t.Errorf("DUQ_ENGINE_RUNTIME is %q, COMPOSE_PROFILES %q after %v; want /dev/null, none and no installation",
			values["DUQ_ENGINE_RUNTIME"], values["COMPOSE_PROFILES"], s.calls)
	}
}

func TestTheNodeIsInstalledFromTheCoresImage(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	node := o.Dir + "/duq-node"
	copied := slices.Index(s.calls, call{kind: "compose", args: "cp duq:/usr/local/bin/duq-node " + node})
	installed := slices.Index(s.calls, call{kind: "program", args: node + " install --env-file " + o.Dir + "/.env"})
	if copied < 0 || installed < copied {
		t.Errorf("the commands are %v, want the node copied out of the core, then installed", s.calls)
	}
}

func TestTheServersNodeDialsTheNodesPortOfTheCore(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_NODES_PORT", "9191", "DUQ_NODE_CORE_ADDR", "127.0.0.1:9090")
	values, _, err := installed(t, existing, "")
	if err != nil {
		t.Fatal(err)
	}
	if values["DUQ_NODE_CORE_ADDR"] != "127.0.0.1:9191" {
		t.Errorf("DUQ_NODE_CORE_ADDR is %q, want 127.0.0.1:9191", values["DUQ_NODE_CORE_ADDR"])
	}
}

func TestADefaultChannelThatCannotPairIsRefusedBeforeEnvIsWritten(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"mute", "unknown"} {
		o, _ := installer(t, nil, map[string]string{"DUQ_ENGINE": provider, "DUQ_DEFAULT_CHANNEL": name}, "\n", &strings.Builder{})
		if err := install.Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "DUQ_DEFAULT_CHANNEL") {
			t.Errorf("Run on %s returned %v, want an error that names DUQ_DEFAULT_CHANNEL", name, err)
		}
		if _, err := os.Stat(filepath.Join(o.Dir, ".env")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("on %s .env: %v, want it not written", name, err)
		}
	}
}
