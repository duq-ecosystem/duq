package install_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
)

// Pipeline: The channel menu offers the adapters that implement the pairing.
// Pipeline: The channel is the first question.
// Pipeline: The answer is the default channel.
// Pipeline: The installer is given the adapters as values.
func TestTheChannelMenuOffersTheAdaptersThatImplementThePairing(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, _ := installer(t, nil, map[string]string{"DUQ_ENGINE": provider, credential: "abc"}, "1\n\n", &out)
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if !strings.HasPrefix(out.String(), "1) chat\nChannel [1-1]: ") {
		t.Errorf("Run printed %q; want the menu of chat alone, beginning %q", out.String(), "1) chat\nChannel [1-1]: ")
	}
	if got := env(t, o.Dir)["DUQ_DEFAULT_CHANNEL"]; got != chat {
		t.Errorf("DUQ_DEFAULT_CHANNEL after Run is %q; want %q", got, chat)
	}
}

// Pipeline: The installer generates the store's key of the size it is given.
// Pipeline: The store key is generated once.
// Pipeline: The node's key is generated once.
func TestTheKeysAreGeneratedOnceAndKept(t *testing.T) {
	t.Parallel()
	o, _ := installer(t, nil, map[string]string{"DUQ_ENGINE": provider, "DUQ_DEFAULT_CHANNEL": chat}, "\n", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	first := env(t, o.Dir)
	storeKey := strconv.Itoa(2 * o.StoreKeySize)
	for key, digits := range map[string]string{"DUQ_POSTGRES_PASSWORD": "32", "DUQ_STORE_KEY": storeKey, "DUQ_NODE_KEY": "64"} {
		if !regexp.MustCompile(`^[0-9a-f]{` + digits + `}$`).MatchString(first[key]) {
			t.Errorf("%s after Run is %q; want %s hexadecimal digits", key, first[key], digits)
		}
	}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if second := env(t, o.Dir); second["DUQ_STORE_KEY"] != first["DUQ_STORE_KEY"] || second["DUQ_NODE_KEY"] != first["DUQ_NODE_KEY"] {
		t.Errorf("the second Run wrote the keys %q and %q; want the first %q and %q", second["DUQ_STORE_KEY"],
			second["DUQ_NODE_KEY"], first["DUQ_STORE_KEY"], first["DUQ_NODE_KEY"])
	}
}

// Pipeline: The credential reaches the core on standard input only.
func TestTheCredentialIsHandedOnTheStandardInputAndWrittenNowhere(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), map[string]string{credential: "xyz-secret"}, "", &strings.Builder{})
	s.no = []string{"credential"}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	handed := slices.Index(s.calls, call{kind: "core", args: "credential", stdin: "xyz-secret"})
	for _, c := range s.calls {
		if strings.Contains(c.args, "xyz-secret") {
			t.Errorf("Run ran the command %q, which names the credential; want no command naming it", c.args)
		}
	}
	for key, value := range env(t, o.Dir) {
		if key == credential || value == "xyz-secret" {
			t.Errorf(".env after Run holds the credential as %s; want it nowhere", key)
		}
	}
	if handed < 0 {
		t.Errorf("Run ran %v; want duq credential given the credential on its standard input", s.calls)
	}
}

// Pipeline: The credential of the chosen channel is asked with its own question.
func TestTheCredentialIsAskedUntilTheChannelAcceptsIt(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, installation(provider), nil, "xyz\nabc\n", &out)
	s.no = []string{"credential"}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if !slices.Contains(s.calls, call{kind: "core", args: "credential", stdin: "abc"}) {
		t.Errorf("Run ran %v; want duq credential given the accepted answer abc", s.calls)
	}
	if strings.Count(out.String(), "Chat token: ") != 2 || strings.Count(out.String(), "refused") != 1 {
		t.Errorf("Run printed %q; want the question twice and the refusal once", out.String())
	}
}

// Pipeline: A kept credential is not asked.
// Pipeline: A credential the store keeps and the platform accepts is not asked for.
func TestAKeptCredentialIsNotAsked(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, installation(provider), nil, "", &out)
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if strings.Contains(out.String(), "Chat token") || slices.ContainsFunc(s.calls, func(c call) bool { return c.args == "credential" }) {
		t.Errorf("Run printed %q and ran %v; want no question and no credential handed", out.String(), s.calls)
	}
}

// Pipeline: On a terminal the installer asks the platform and the engine.
// Pipeline: Without a terminal the installer reads what Duq keeps.
func TestOnlyOnATerminalTheInstallerAsksWhatIsAccepted(t *testing.T) {
	t.Parallel()
	for terminal, flag := range map[bool]string{true: "accepted", false: "status"} {
		o, s := installer(t, installation(withRuntime), nil, "", &strings.Builder{})
		o.Terminal = terminal
		if err := install.Run(t.Context(), o); err != nil {
			t.Fatalf("Run = %v; want nil", err)
		}
		want := []call{{kind: flag, args: "duq credential"}, {kind: "status", args: "duq pair"}, {kind: flag, args: "engine login"}}
		asked := slices.DeleteFunc(slices.Clone(s.calls), func(c call) bool { return c.kind != "status" && c.kind != "accepted" })
		if !slices.Equal(asked, want) {
			t.Errorf("Run with a terminal %t asked %v; want %v", terminal, asked, want)
		}
	}
}

// Pipeline: A kept credential the platform refuses is asked again on a terminal.
func TestAKeptCredentialThePlatformRefusesIsAskedAgainOnATerminal(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, installation(provider), nil, "abc\n", &out)
	o.Terminal, s.no = true, []string{"credential"}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if !slices.Contains(s.calls, call{kind: "accepted", args: "duq credential"}) ||
		!slices.Contains(s.calls, call{kind: "core", args: "credential", stdin: "abc"}) || strings.Count(out.String(), "Chat token: ") != 1 {
		t.Errorf("Run printed %q and ran %v; want the kept credential asked of the platform, the question once and "+
			"the answer abc given to duq credential", out.String(), s.calls)
	}
}

// Pipeline: An engine that keeps no sign-in is signed in on a terminal only.
func TestAnEngineThatKeepsNoSignInIsSignedInOnATerminalOnly(t *testing.T) {
	t.Parallel()
	for _, terminal := range []bool{true, false} {
		o, s := installer(t, installation(keepsNone), nil, "", &strings.Builder{})
		withoutKeptSignIn(o.Engines)
		o.Terminal, s.no = terminal, []string{"login"}
		if err := install.Run(t.Context(), o); err != nil {
			t.Fatalf("Run = %v; want nil", err)
		}
		asked := slices.Contains(s.calls, call{kind: "accepted", args: "engine login"})
		signedIn := slices.Contains(s.calls, call{kind: "dialogue", args: "engine login", terminal: true})
		kept := slices.Contains(s.calls, call{kind: "status", args: "engine login"})
		if asked != terminal || signedIn != terminal || kept {
			t.Errorf("Run with a terminal %t ran %v; want the runtime asked and the sign-in run on a terminal only, "+
				"and no status of a kept sign-in", terminal, s.calls)
		}
	}
}

func TestTheNodesKeyIsGivenOnTheStandardInput(t *testing.T) {
	t.Parallel()
	existing := installation(provider)
	o, s := installer(t, existing, nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if !slices.Contains(s.calls, call{kind: "core", args: "node --name server --tls-pin", stdin: existing["DUQ_NODE_KEY"]}) {
		t.Errorf("Run ran %v; want duq node --name server --tls-pin given the node's key on its standard input", s.calls)
	}
}

func TestAnInstallationWithoutAnOwnerPairsOneAndClosesWithTheChannelsLine(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, installation(provider), nil, "", &out)
	s.no = []string{"pair"}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if !slices.Contains(s.calls, call{kind: "dialogue", args: "duq pair"}) {
		t.Errorf("Run ran %v; want the dialogue duq pair", s.calls)
	}
	if !strings.HasSuffix(out.String(), "Duq is installed.\n") {
		t.Errorf("Run printed %q; want the closing line %q last", out.String(), "Duq is installed.\n")
	}
}

// Pipeline: A run that pairs no one closes without the channel's line.
func TestAPairedInstallationPairsNoOne(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, installation(provider), nil, "", &out)
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if slices.Contains(s.calls, call{kind: "dialogue", args: "duq pair"}) {
		t.Errorf("Run of a paired installation ran %v; want no dialogue duq pair", s.calls)
	}
	if !strings.HasSuffix(out.String(), "Duq is installed.\n") {
		t.Errorf("Run of a paired installation printed %q; want nothing after Duq is installed.", out.String())
	}
}

// Pipeline: An interrupted dialogue in the container ends the installer as an interruption.
func TestADialogueTheOwnerInterruptedEndsTheInstaller(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), nil, "", &strings.Builder{})
	s.no, s.failed = []string{"pair"}, map[string]error{"dialogue pair": install.ErrDialogueInterrupted}
	err := install.Run(t.Context(), o)
	if !errors.Is(err, install.ErrDialogueInterrupted) || slices.ContainsFunc(s.calls, func(c call) bool { return c.args == "up -d --wait --remove-orphans" }) {
		t.Errorf("Run = %v after %v; want %v before the start", err, s.calls, install.ErrDialogueInterrupted)
	}
}

// Pipeline: A pairing status that is an error stops the installer.
// Pipeline: A status that is neither yes nor no stops the installer.
func TestAStatusThatIsNeitherYesNorNoEndsTheInstaller(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"login", "pair"} {
		o, s := installer(t, installation(provider), nil, "", &strings.Builder{})
		failure := errors.New("exit status 2")
		s.no, s.failed = []string{command}, map[string]error{"status " + command: failure}
		err := install.Run(t.Context(), o)
		if !errors.Is(err, failure) || slices.ContainsFunc(s.calls, func(c call) bool {
			return c.args == "duq "+command && c.kind == "dialogue" || c.args == "up -d --wait --remove-orphans"
		}) {
			t.Errorf("Run with a failing status of %s = %v after %v; want its error before its dialogue and the start",
				command, err, s.calls)
		}
	}
}

// Pipeline: The image of the environment replaces the image of the installation.
func TestTheImageOfTheEnvironmentReplacesTheImageOfTheInstallation(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_IMAGE", "registry.example/duq:1")
	o, _ := installer(t, existing, map[string]string{"DUQ_IMAGE": "registry.example/duq:2", "DUQ_HTTP_PORT": "9999"}, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if got := env(t, o.Dir); got["DUQ_IMAGE"] != "registry.example/duq:2" || got["DUQ_HTTP_PORT"] != existing["DUQ_HTTP_PORT"] {
		t.Errorf("DUQ_IMAGE after Run is %q and DUQ_HTTP_PORT %q; want the environment's image and the kept port %q",
			got["DUQ_IMAGE"], got["DUQ_HTTP_PORT"], existing["DUQ_HTTP_PORT"])
	}
}

func TestTheEngineIsSignedInInTheServiceThatRunsIt(t *testing.T) {
	t.Parallel()
	for name, service := range map[string]string{provider: "duq", withRuntime: "engine"} {
		o, s := installer(t, installation(name), nil, "", &strings.Builder{})
		s.no = []string{"login"}
		if err := install.Run(t.Context(), o); err != nil {
			t.Fatalf("Run = %v; want nil", err)
		}
		if !slices.Contains(s.calls, call{kind: "dialogue", args: service + " login"}) {
			t.Errorf("Run on the engine %s ran %v; want the dialogue %s login", name, s.calls, service)
		}
	}
}

func TestTheStartOfAnEngineWithoutARuntimeRemovesTheRuntimesServiceFirst(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	removed := slices.Index(s.calls, call{kind: "compose", envFile: ".env", args: "--profile runtime rm --stop --force engine"})
	started := slices.Index(s.calls, call{kind: "compose", envFile: ".env", args: "up -d --wait --remove-orphans"})
	if removed < 0 || started < removed {
		t.Errorf("Run ran %v; want the runtime's service removed before the start", s.calls)
	}
}

// Pipeline: The installer of a runtime runs with the home directory it is given.
func TestTheRuntimeOfAnEngineIsInstalledWhereItIsMissing(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(withRuntime), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	values := env(t, o.Dir)
	if values["DUQ_ENGINE_RUNTIME"] != s.runtimePath || values["COMPOSE_PROFILES"] != "runtime" ||
		!slices.Contains(s.calls, call{kind: "shell", args: "install the runtime", stdin: "HOME=" + o.Home}) {
		t.Errorf("DUQ_ENGINE_RUNTIME after Run is %q, COMPOSE_PROFILES %q after %v; want the installed %q and runtime",
			values["DUQ_ENGINE_RUNTIME"], values["COMPOSE_PROFILES"], s.calls, s.runtimePath)
	}
}

func TestAnEngineWithoutARuntimeHasNone(t *testing.T) {
	t.Parallel()
	o, s := installer(t, with(installation(provider), "COMPOSE_PROFILES", "stale"), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	values := env(t, o.Dir)
	if values["DUQ_ENGINE_RUNTIME"] != "/dev/null" || values["COMPOSE_PROFILES"] != "" ||
		slices.ContainsFunc(s.calls, func(c call) bool { return c.kind == "shell" }) {
		t.Errorf("DUQ_ENGINE_RUNTIME after Run is %q, COMPOSE_PROFILES %q after %v; want /dev/null, none and no installation",
			values["DUQ_ENGINE_RUNTIME"], values["COMPOSE_PROFILES"], s.calls)
	}
}

// Pipeline: The node's program is taken out of the image.
func TestTheNodesProgramIsTakenOutOfTheImage(t *testing.T) {
	t.Parallel()
	o, s := installer(t, with(installation(provider), "DUQ_IMAGE", "registry.example/duq:1"), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	node := o.Dir + "/duq-node"
	copied := slices.Index(s.calls, call{kind: "copy", args: "registry.example/duq:1 duq-node " + node})
	installed := slices.Index(s.calls, call{kind: "program", args: node + " install --env-file " + o.Dir + "/.env"})
	stackCopied := slices.ContainsFunc(s.calls, func(c call) bool { return c.kind == "compose" && strings.HasPrefix(c.args, "cp ") })
	if copied < 0 || installed < copied || stackCopied {
		t.Errorf("Run ran %v; want duq-node copied out of the image, then installed, and no cp of the stack", s.calls)
	}
}

func TestTheCopyOfTheNodesProgramWritesToItsStep(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	o, s := installer(t, installation(provider), nil, "", out)
	s.copyStderr = "copied duq-node\n"
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if !strings.Contains(out.String(), "copied duq-node\n") {
		t.Errorf("the installer printed %q; want the standard error of the copy in its step", out.String())
	}
}

// installed runs the installer on the installation existing with answers, and returns the variables it wrote, what it
// printed, and its error.
func installed(t *testing.T, existing map[string]string, answers string) (map[string]string, string, error) {
	t.Helper()
	var out strings.Builder
	o, _ := installer(t, existing, nil, answers, &out)
	err := install.Run(t.Context(), o)
	return env(t, o.Dir), out.String(), err
}

func TestTheServersNodeDialsTheNodesPortOfTheCore(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_NODES_PORT", "9191", "DUQ_NODE_CORE_ADDR", "127.0.0.1:9090")
	values, _, err := installed(t, existing, "")
	if err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if values["DUQ_NODE_CORE_ADDR"] != "127.0.0.1:9191" {
		t.Errorf("DUQ_NODE_CORE_ADDR after Run is %q; want %q", values["DUQ_NODE_CORE_ADDR"], "127.0.0.1:9191")
	}
}

func TestADefaultChannelThatCannotPairIsRefusedBeforeEnvIsWritten(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"mute", "unknown"} {
		o, _ := installer(t, nil, map[string]string{"DUQ_ENGINE": provider, "DUQ_DEFAULT_CHANNEL": name}, "\n", &strings.Builder{})
		if err := install.Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "DUQ_DEFAULT_CHANNEL") {
			t.Errorf("Run on the channel %s = %v; want an error that names DUQ_DEFAULT_CHANNEL", name, err)
		}
		if _, err := os.Stat(filepath.Join(o.Dir, ".env")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Stat of .env after Run on the channel %s = %v; want %v", name, err, fs.ErrNotExist)
		}
	}
}

// Pipeline: A configuration that fails a check replaces neither file.
func TestAConfigurationThatFailsACheckReplacesNeitherFile(t *testing.T) {
	t.Parallel()
	o, s := installer(t, with(installation(provider), "DUQ_ENGINE", "nothing"), nil, "", &strings.Builder{})
	if err := os.WriteFile(filepath.Join(o.Dir, "compose.yaml"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(o.Dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if err := install.Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "DUQ_ENGINE") {
		t.Errorf("Run with DUQ_ENGINE=nothing = %v; want an error that names DUQ_ENGINE", err)
	}
	if got, err := os.ReadFile(filepath.Join(o.Dir, "compose.yaml")); err != nil || string(got) != "old" {
		t.Errorf("compose.yaml after Run holds %q (%v); want old", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(o.Dir, ".env")); err != nil || string(got) != string(before) {
		t.Errorf(".env after Run is %q (%v); want it unchanged", got, err)
	}
	if len(s.calls) != 0 {
		t.Errorf("Run ran %v; want nothing of the stack", s.calls)
	}
}

// Pipeline: The installer chooses the service and the profile by the engine.
// Pipeline: The runtime's service is removed before the stack starts.
func TestTheStatusTheProfileAndTheStartFollowTheEngine(t *testing.T) {
	t.Parallel()
	for _, engine := range []struct {
		name, service, profiles string
		start                   []string
	}{
		{name: provider, service: "duq", start: []string{"--profile runtime rm --stop --force engine", "up -d --wait --remove-orphans"}},
		{name: withRuntime, service: "engine", profiles: "runtime", start: []string{"up -d --wait --remove-orphans"}},
	} {
		o, s := installer(t, installation(engine.name), nil, "", &strings.Builder{})
		if err := install.Run(t.Context(), o); err != nil {
			t.Fatalf("Run on the engine %s = %v; want nil", engine.name, err)
		}
		if !slices.Contains(s.calls, call{kind: "status", args: engine.service + " login"}) {
			t.Errorf("Run on the engine %s ran %v; want the status of login in the service %s", engine.name, s.calls, engine.service)
		}
		if profiles := env(t, o.Dir)["COMPOSE_PROFILES"]; profiles != engine.profiles {
			t.Errorf("COMPOSE_PROFILES after Run on the engine %s is %q; want %q", engine.name, profiles, engine.profiles)
		}
		var start []string
		for _, c := range s.calls {
			if c.kind == "compose" {
				start = append(start, c.args)
			}
		}
		if !slices.Equal(start, engine.start) {
			t.Errorf("Run on the engine %s started the stack by %q; want %q", engine.name, start, engine.start)
		}
	}
}

// Pipeline: The installer asks the questions of the first versions.
func TestTheInstallerAsksTheQuestionsOfTheFirstVersions(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, nil, nil, "1\n1\nabc\n", &out)
	s.no = []string{"credential", "login"}
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	printed := out.String()
	channel, engine, token := strings.Index(printed, "Channel [1-1]: "), strings.Index(printed, "Engine [1-2]: "),
		strings.Index(printed, "Chat token: ")
	signIn := slices.Index(s.calls, call{kind: "dialogue", args: "duq login"})
	if channel < 0 || engine < channel || token < engine || signIn < 0 {
		t.Errorf("Run printed %q and ran %v; want Channel, Engine, the chat's token, then the engine's sign-in", printed, s.calls)
	}
	if strings.Contains(printed, "address") || strings.Contains(printed, "Forward") {
		t.Errorf("Run printed %q; want no line of an address or of a forwarding", printed)
	}
}

// Pipeline: The variables of the public address leave .env.
func TestTheVariablesOfThePublicAddressLeaveTheEnvFile(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	existing := installation(provider)
	o, s := installer(t, existing, nil, "", &out)
	file, err := os.OpenFile(filepath.Join(o.Dir, ".env"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("OpenFile(.env) = %v; want nil", err)
	}
	_, err = file.WriteString("DUQ_PUBLIC_URL=https://duq.example\nDUQ_PUBLIC_HOST=duq.example\nDUQ_PUBLIC_EDGE=true\nDUQ_PUBLIC_PORT=8081\n")
	if err = errors.Join(err, file.Close()); err != nil {
		t.Fatalf("appending to .env = %v; want nil", err)
	}

	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}

	values := env(t, o.Dir)
	for _, key := range []string{"DUQ_PUBLIC_URL", "DUQ_PUBLIC_HOST", "DUQ_PUBLIC_EDGE", "DUQ_PUBLIC_PORT"} {
		if value, ok := values[key]; ok {
			t.Errorf("%s after Run is %q; want it gone", key, value)
		}
	}
	for key, value := range existing {
		if key != "DUQ_NODE_CORE_ADDR" && values[key] != value {
			t.Errorf("%s after Run is %q; want the kept %q", key, values[key], value)
		}
	}
	if out.String() != "Duq is installed.\n" || !slices.Contains(s.calls, call{kind: "compose", envFile: ".env", args: "up -d --wait --remove-orphans"}) {
		t.Errorf("Run printed %q and ran %v; want no question and up -d --wait --remove-orphans", out.String(), s.calls)
	}
}

// Pipeline: A default channel that is no adapter stops the installer.
func TestPipelineADefaultChannelThatIsNoAdapterStopsTheInstaller(t *testing.T) {
	t.Parallel()
	o, s := installer(t, with(installation(provider), "DUQ_DEFAULT_CHANNEL", "pigeon"), nil, "", &strings.Builder{})
	if err := install.Run(t.Context(), o); err == nil ||
		!strings.Contains(err.Error(), "DUQ_DEFAULT_CHANNEL") || !strings.Contains(err.Error(), "pigeon") {
		t.Errorf("Run with DUQ_DEFAULT_CHANNEL=pigeon = %v; want an error that names DUQ_DEFAULT_CHANNEL and pigeon", err)
	}
	if len(s.calls) != 0 {
		t.Errorf("Run ran %v; want nothing of the stack", s.calls)
	}
}

// recordedScreen is an install.Screen in memory that records every call made through it.
type recordedScreen struct {
	events []string
}

func (r *recordedScreen) Header() error {
	r.events = append(r.events, "header")
	return nil
}

func (r *recordedScreen) Choose(_ context.Context, question string, options []install.Option) (string, error) {
	r.events = append(r.events, "choose:"+question)
	return options[0].Name, nil
}

func (r *recordedScreen) Ask(_ context.Context, question install.Question, _ install.Check) (string, error) {
	r.events = append(r.events, "ask:"+question.Title)
	return "abc", nil
}

func (r *recordedScreen) Step(ctx context.Context, title string, run func(ctx context.Context, stdout, stderr io.Writer) error) error {
	r.events = append(r.events, "step:"+title)
	return run(ctx, io.Discard, io.Discard)
}

func (r *recordedScreen) Done(title, _ string) error {
	r.events = append(r.events, "done:"+title)
	return nil
}

// Pipeline: The installer writes nothing past its screen.
func TestPipelineTheInstallerWritesNothingPastItsScreen(t *testing.T) {
	t.Parallel()
	o, _ := installer(t, installation(provider), nil, "", nil)
	scr := &recordedScreen{}
	o.Screen = scr
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	want := []string{"header", "step:Database", "step:Starting Duq", "step:Node", "done:Duq is installed."}
	if !slices.Equal(scr.events, want) {
		t.Errorf("Run called the screen with %q; want %q", scr.events, want)
	}
}

func TestVoiceImageProfileAndTLSPinProvisioning(t *testing.T) {
	t.Parallel()
	o, s := installer(t, nil, map[string]string{
		"DUQ_ENGINE":          provider,
		"DUQ_DEFAULT_CHANNEL": chat,
		"DUQ_VOICE_IMAGE":     "ghcr.io/duq-ecosystem/duq-voice:latest",
	}, "\n", &strings.Builder{})
	s.nodePin = "sha256:testpin"
	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	got := env(t, o.Dir)
	if got["COMPOSE_PROFILES"] != "voice" {
		t.Errorf("COMPOSE_PROFILES = %q; want %q", got["COMPOSE_PROFILES"], "voice")
	}
	if got["DUQ_NODE_TLS_PIN"] != "sha256:testpin" {
		t.Errorf("DUQ_NODE_TLS_PIN = %q; want %q", got["DUQ_NODE_TLS_PIN"], "sha256:testpin")
	}
	o2, s2 := installer(t, installation(provider), nil, "", &strings.Builder{})
	s2.failed = map[string]error{"core node": errors.New("node failed")}
	if err := install.Run(t.Context(), o2); err == nil {
		t.Fatal("Run with core node error expected error")
	}
}
