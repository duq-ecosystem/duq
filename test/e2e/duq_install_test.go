package e2e

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq"
	"github.com/duq-ecosystem/duq/test/doubles/telegram"
)

// token has the format of a bot token; the Telegram double accepts any token it was not told to refuse.
const token = "1:test-token-test-token-test-token-te" //nolint:gosec // G101: a placeholder of the format of a token.

// questions are the beginnings of the questions of the installer.
var questions = []string{"Telegram bot token", "Is this you?", "Engine ["}

// installation is a run of duq install with a pipe as its standard input, a PATH that starts with the Docker and
// curl doubles, a node program that records its arguments, and the Telegram double.
type installation struct {
	t    *testing.T
	dir  string
	home string
	log  string
	tg   *telegram.Double
	// env is the environment of the installer without the values it asks for.
	env []string
}

func newInstallation(t *testing.T) *installation {
	t.Helper()
	work := t.TempDir()
	log := filepath.Join(work, "docker.log")
	node := filepath.Join(work, "duq-node")
	script := "#!/bin/sh\necho \"duq-node $*\" >> \"$DOCKER_DOUBLE_LOG\"\n"
	if err := os.WriteFile(node, []byte(script), 0o700); err != nil { //nolint:gosec // G306: a program.
		t.Fatal(err)
	}
	binary(t, "curl")
	i := &installation{t: t, dir: t.TempDir(), home: t.TempDir(), log: log, tg: telegram.Start(t, "127.0.0.1:0")}
	i.env = []string{
		"PATH=" + filepath.Dir(binary(t, "docker")) + ":/usr/bin:/bin",
		"HOME=" + i.home,
		"DOCKER_DOUBLE_LOG=" + log,
		"DOCKER_DOUBLE_NODE=" + node,
		"DOCKER_DOUBLE_ENGINE=" + binary(t, "antigravity"),
		"DUQ_TELEGRAM_API_URL=" + i.tg.URL(),
	}
	return i
}

// answered is the environment of the installer with every value it would ask for.
func (i *installation) answered() []string {
	return append(slices.Clone(i.env),
		"DUQ_TELEGRAM_OWNER_ID="+strconv.Itoa(ownerID),
		"DUQ_ENGINE=antigravity",
		"DUQ_ENGINE_RUNTIME="+binary(i.t, "antigravity"),
		"DUQ_TELEGRAM_BOT_TOKEN="+token,
	)
}

// run runs duq install into the installation's directory with the environment and the input.
func (i *installation) run(env []string, input string) (stdout, stderr string, code int) {
	i.t.Helper()
	p := startWithInput(i.t, binary(i.t, "duq"), env, strings.NewReader(input), "install", "--dir", i.dir)
	lines, code := p.exit()
	return strings.Join(lines, "\n"), p.stderr.String(), code
}

// succeed runs duq install like run and fails the test unless it exits with 0.
func (i *installation) succeed(env []string, input string) (stdout string) {
	i.t.Helper()
	stdout, stderr, code := i.run(env, input)
	if code != 0 {
		i.t.Fatalf("duq install exited with %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	return stdout
}

// dotenv returns the KEY=value lines of the written .env, in order.
func (i *installation) dotenv() []string {
	i.t.Helper()
	return keyValues(i.t, filepath.Join(i.dir, ".env"))
}

// value returns the value of key in the written .env.
func (i *installation) value(key string) string {
	i.t.Helper()
	return envValue(i.t, i.dotenv(), key)
}

// calls returns the lines of the calls of the Docker double and the node program, in order.
func (i *installation) calls() []string {
	i.t.Helper()
	data, err := os.ReadFile(i.log)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		i.t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// keyValues returns the KEY=value lines of the file, in order.
func keyValues(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	var out []string
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		if line := lines.Text(); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// exampleLines returns the KEY=value lines of .env.example, in order.
func exampleLines() []string {
	var out []string
	for line := range strings.Lines(duq.EnvExample) {
		if line = strings.TrimSuffix(line, "\n"); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func assertAskedNothing(t *testing.T, stdout string) {
	t.Helper()
	for _, q := range questions {
		if strings.Contains(stdout, q) {
			t.Errorf("the installer asked %q:\n%s", q, stdout)
		}
	}
}

func TestExistingConfigurationIsKept(t *testing.T) {
	i := newInstallation(t)
	var kept []string
	for _, line := range exampleLines() {
		key, value, _ := strings.Cut(line, "=")
		switch key {
		case "DUQ_POSTGRES_PASSWORD":
			value = "kept"
		case "DUQ_TELEGRAM_BOT_TOKEN":
			value = token
		case "DUQ_TELEGRAM_OWNER_ID":
			value = "7"
		case "DUQ_ENGINE_RUNTIME":
			value = binary(t, "antigravity")
		}
		kept = append(kept, key+"="+value)
	}
	existing := strings.Join(append(slices.Clone(kept), "DUQ_EXTRA=extra"), "\n") + "\n"
	if err := os.WriteFile(filepath.Join(i.dir, ".env"), []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	assertAskedNothing(t, i.succeed(i.env, ""))
	if got := i.dotenv(); !slices.Equal(got, kept) {
		t.Errorf(".env holds %q, want %q", got, kept)
	}
}

func TestInstallerAddsTheContextLimitsToAnExistingConfiguration(t *testing.T) {
	i := newInstallation(t)
	limits := []string{"DUQ_CONTEXT_LIMIT", "DUQ_CONTEXT_KEEP_TURNS"}
	var existing []string
	for _, line := range exampleLines() {
		key, _, _ := strings.Cut(line, "=")
		switch key {
		case "DUQ_CONTEXT_LIMIT", "DUQ_CONTEXT_KEEP_TURNS":
			continue
		case "DUQ_POSTGRES_PASSWORD":
			line = key + "=kept"
		case "DUQ_TELEGRAM_BOT_TOKEN":
			line = key + "=" + token
		case "DUQ_TELEGRAM_OWNER_ID":
			line = key + "=7"
		case "DUQ_ENGINE_RUNTIME":
			line = key + "=" + binary(t, "antigravity")
		}
		existing = append(existing, line)
	}
	if err := os.WriteFile(filepath.Join(i.dir, ".env"), []byte(strings.Join(existing, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	i.succeed(i.env, "")
	written := i.dotenv()
	for _, line := range existing {
		if !slices.Contains(written, line) {
			t.Errorf(".env lost %s; it holds %q", line, written)
		}
	}
	for _, key := range limits {
		if got, want := i.value(key), envValue(t, exampleLines(), key); got != want {
			t.Errorf(".env holds %s=%s, want %s", key, got, want)
		}
	}
}

func TestValuesOfTheEnvironmentAreNotAsked(t *testing.T) {
	i := newInstallation(t)
	assertAskedNothing(t, i.succeed(i.answered(), ""))
	var keys []string
	for _, line := range i.dotenv() {
		key, _, _ := strings.Cut(line, "=")
		keys = append(keys, key)
	}
	var want []string
	for _, line := range exampleLines() {
		key, _, _ := strings.Cut(line, "=")
		want = append(want, key)
	}
	if !slices.Equal(keys, want) {
		t.Errorf(".env holds the variables %q, want %q", keys, want)
	}
	for _, kv := range i.answered()[len(i.env):] {
		key, value, _ := strings.Cut(kv, "=")
		if got := i.value(key); got != value {
			t.Errorf(".env holds %s=%s, want %s", key, got, value)
		}
	}
}

func TestDatabasePasswordIsGenerated(t *testing.T) {
	hex32 := regexp.MustCompile(`^[0-9a-f]{32}$`)
	var passwords []string
	for range 2 {
		i := newInstallation(t)
		i.succeed(i.answered(), "")
		password := i.value("DUQ_POSTGRES_PASSWORD")
		if !hex32.MatchString(password) {
			t.Errorf("DUQ_POSTGRES_PASSWORD=%s, want 32 hexadecimal digits", password)
		}
		passwords = append(passwords, password)
	}
	if passwords[0] == passwords[1] {
		t.Errorf("both installations have the password %s", passwords[0])
	}
}

func TestConfigurationIsReadableByRootOnly(t *testing.T) {
	i := newInstallation(t)
	i.succeed(i.answered(), "")
	info, err := os.Stat(filepath.Join(i.dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf(".env has the mode %v, want 0600", info.Mode().Perm())
	}
}

// withoutBot is the environment of the installer with every value it would ask for but the bot token and the owner.
func (i *installation) withoutBot() []string {
	return withEnv(withEnv(i.answered(), "DUQ_TELEGRAM_BOT_TOKEN", nil), "DUQ_TELEGRAM_OWNER_ID", nil)
}

func TestInstallAsksForTheBotTokenAndFindsTheOwner(t *testing.T) {
	i := newInstallation(t)
	i.tg.Add(telegram.PressStart(42, "Ann"))
	stdout := i.succeed(i.withoutBot(), token+"\ny\n")
	for _, want := range []string{"https://t.me/duq_bot", "Owner: Ann (42)"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the installer did not print %q:\n%s", want, stdout)
		}
	}
	if got := i.value("DUQ_TELEGRAM_BOT_TOKEN"); got != token {
		t.Errorf(".env holds the token %s, want %s", got, token)
	}
	if got := i.value("DUQ_TELEGRAM_OWNER_ID"); got != "42" {
		t.Errorf(".env holds DUQ_TELEGRAM_OWNER_ID=%s, want 42", got)
	}

	env := withEnv(withEnv(coreEnv(t), "DUQ_TELEGRAM_API_URL", ptr(i.tg.URL())), "DUQ_TELEGRAM_OWNER_ID", ptr("42"))
	if _, stderr, code := run(t, binary(t, "antigravity"), []string{"HOME=" + envValue(t, env, "DUQ_ENGINE_DIR")}, "login", "--no-browser"); code != 0 {
		t.Fatalf("sign-in of the engine double: exit code %d; stderr: %s", code, stderr)
	}
	startCore(t, env)
	// Messages go out in order, so an answer to the Start would come before the answer to the sentinel.
	i.tg.Add(telegram.Text(42, 42, "private", "sentinel"))
	for _, want := range []string{greeting, "echo: sentinel"} {
		if msg := <-i.tg.Sent(); msg.ChatID != 42 || msg.Text != want {
			t.Fatalf("sent %+v, want %q to the chat 42", msg, want)
		}
	}
}

func TestInvalidBotTokenIsAskedAgain(t *testing.T) {
	const refused = "2:refused-refused-refused-refused-ref"
	i := newInstallation(t)
	i.tg.Refuse(refused)
	i.tg.Add(telegram.PressStart(42, "Ann"))
	stdout := i.succeed(i.withoutBot(), refused+"\n"+token+"\ny\n")
	if !strings.Contains(stdout, "Telegram refused this token.") {
		t.Errorf("the installer did not print the refusal:\n%s", stdout)
	}
	if n := strings.Count(stdout, "Telegram bot token"); n != 2 {
		t.Errorf("the installer asked for the token %d times, want 2:\n%s", n, stdout)
	}
	if got := i.value("DUQ_TELEGRAM_BOT_TOKEN"); got != token {
		t.Errorf(".env holds the token %s, want %s", got, token)
	}
}

func TestDeclinedOwnerWaitsForTheNextSender(t *testing.T) {
	i := newInstallation(t)
	i.tg.Add(telegram.PressStart(41, "Bob"))
	i.tg.Add(telegram.PressStart(42, "Ann"))
	i.succeed(i.withoutBot(), token+"\nn\ny\n")
	if got := i.value("DUQ_TELEGRAM_OWNER_ID"); got != "42" {
		t.Errorf(".env holds DUQ_TELEGRAM_OWNER_ID=%s, want 42", got)
	}
}

func TestInstallOffersTheEngineAdapters(t *testing.T) {
	i := newInstallation(t)
	stdout := i.succeed(withEnv(i.answered(), "DUQ_ENGINE", nil), "1\n")
	for _, line := range []string{"1) antigravity", "2) claude", "3) native"} {
		if !strings.Contains(stdout, line) {
			t.Errorf("the installer did not print %q:\n%s", line, stdout)
		}
	}
	if got := i.value("DUQ_ENGINE"); got != "antigravity" {
		t.Errorf(".env holds DUQ_ENGINE=%s, want antigravity", got)
	}
	i.assertNoModel()
}

// assertNoModel checks that the written .env names no model.
func (i *installation) assertNoModel() {
	i.t.Helper()
	for _, line := range i.dotenv() {
		if strings.HasPrefix(line, "DUQ_ENGINE_MODEL=") {
			i.t.Errorf(".env holds %s", line)
		}
	}
}

func TestUnknownEngineChoiceIsAskedAgain(t *testing.T) {
	i := newInstallation(t)
	stdout := i.succeed(withEnv(i.answered(), "DUQ_ENGINE", nil), "7\n1\n")
	if n := strings.Count(stdout, "Engine [1-3]: "); n != 2 {
		t.Errorf("the installer asked %q %d times, want 2:\n%s", "Engine [1-3]: ", n, stdout)
	}
	if got := i.value("DUQ_ENGINE"); got != "antigravity" {
		t.Errorf(".env holds DUQ_ENGINE=%s, want antigravity", got)
	}
}

// assertValues checks the values of the written .env.
func (i *installation) assertValues(want map[string]string) {
	i.t.Helper()
	for key, value := range want {
		if got := i.value(key); got != value {
			i.t.Errorf(".env holds %s=%s, want %s", key, got, value)
		}
	}
}

func TestInstallWritesTheAddressOfTheChosenEngine(t *testing.T) {
	i := newInstallation(t)
	i.succeed(withEnv(i.answered(), "DUQ_ENGINE", nil), "3\n")
	i.assertValues(map[string]string{
		"DUQ_ENGINE":     "native",
		"DUQ_ENGINE_URL": "https://api.deepseek.com",
	})
	i.assertNoModel()
}

func TestEngineWithoutARuntimeInstallsNone(t *testing.T) {
	i := newInstallation(t)
	stdout := i.succeed(withEnv(withEnv(i.answered(), "DUQ_ENGINE", nil), "DUQ_ENGINE_RUNTIME", nil), "3\n")
	if strings.Contains(stdout, "runtime installed") {
		t.Errorf("the runtime's installer ran:\n%s", stdout)
	}
	i.assertValues(map[string]string{"DUQ_ENGINE_RUNTIME": "/dev/null"})
}

// writeInstalled writes the .env of an installation on the engine antigravity with the runtime, the password "kept",
// the bot token and the owner 7.
func (i *installation) writeInstalled(runtime string) {
	i.t.Helper()
	var lines []string
	for _, line := range exampleLines() {
		key, _, _ := strings.Cut(line, "=")
		switch key {
		case "DUQ_POSTGRES_PASSWORD":
			line = key + "=kept"
		case "DUQ_TELEGRAM_BOT_TOKEN":
			line = key + "=" + token
		case "DUQ_TELEGRAM_OWNER_ID":
			line = key + "=7"
		case "DUQ_ENGINE":
			line = key + "=antigravity"
		case "DUQ_ENGINE_RUNTIME":
			line = key + "=" + runtime
		}
		lines = append(lines, line)
	}
	if err := os.WriteFile(filepath.Join(i.dir, ".env"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		i.t.Fatal(err)
	}
}

func TestInstallSwitchesAnInstallationToAnotherEngine(t *testing.T) {
	i := newInstallation(t)
	i.writeInstalled(binary(t, "antigravity"))
	i.succeed(append(slices.Clone(i.env), "DUQ_ENGINE=native"), "")
	i.assertValues(map[string]string{
		"DUQ_ENGINE":             "native",
		"DUQ_ENGINE_URL":         "https://api.deepseek.com",
		"DUQ_ENGINE_RUNTIME":     "/dev/null",
		"DUQ_TELEGRAM_BOT_TOKEN": token,
		"DUQ_TELEGRAM_OWNER_ID":  "7",
		"DUQ_POSTGRES_PASSWORD":  "kept",
	})
}

func TestSameEngineInTheEnvironmentChangesNothing(t *testing.T) {
	i := newInstallation(t)
	runtime := filepath.Join(t.TempDir(), "agy")
	if err := os.WriteFile(runtime, nil, 0o700); err != nil { //nolint:gosec // G306: an executable file.
		t.Fatal(err)
	}
	i.writeInstalled(runtime)
	i.succeed(append(slices.Clone(i.env), "DUQ_ENGINE=antigravity"), "")
	i.assertValues(map[string]string{"DUQ_ENGINE_RUNTIME": runtime})
}

// installedRuntime is where the curl double installs the runtime of the engine antigravity.
func (i *installation) installedRuntime() string {
	return filepath.Join(i.home, ".local", "bin", "agy")
}

func TestInstallSetsTheClaudeEngineUp(t *testing.T) {
	i := newInstallation(t)
	stdout := i.succeed(withEnv(withEnv(i.answered(), "DUQ_ENGINE", nil), "DUQ_ENGINE_RUNTIME", nil), "2\n")
	if n := strings.Count(stdout, "runtime installed"); n != 1 {
		t.Errorf("the installer of the Claude CLI ran %d times, want 1:\n%s", n, stdout)
	}
	cli := filepath.Join(i.home, ".local", "bin", "claude")
	i.assertValues(map[string]string{"DUQ_ENGINE": "claude", "DUQ_ENGINE_URL": "", "DUQ_ENGINE_RUNTIME": cli})
	if info, err := os.Stat(cli); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the installed CLI is not an executable file: %v", err)
	}
}

func TestInstallInstallsAMissingRuntime(t *testing.T) {
	i := newInstallation(t)
	stdout := i.succeed(withEnv(i.answered(), "DUQ_ENGINE_RUNTIME", nil), "")
	if n := strings.Count(stdout, "runtime installed"); n != 1 {
		t.Errorf("the runtime's installer ran %d times, want 1:\n%s", n, stdout)
	}
	if got := i.value("DUQ_ENGINE_RUNTIME"); got != i.installedRuntime() {
		t.Errorf(".env holds DUQ_ENGINE_RUNTIME=%s, want %s", got, i.installedRuntime())
	}
	if info, err := os.Stat(i.installedRuntime()); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the installed runtime is not an executable file: %v", err)
	}
}

func TestInstalledRuntimeIsNotInstalledAgain(t *testing.T) {
	i := newInstallation(t)
	stdout := i.succeed(i.answered(), "")
	if strings.Contains(stdout, "runtime installed") {
		t.Errorf("the runtime's installer ran:\n%s", stdout)
	}
	if _, err := os.Stat(i.installedRuntime()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the runtime was installed again: %v", err)
	}
}

func TestRuntimeInstallerThatLeavesNoExecutableFailsTheInstall(t *testing.T) {
	i := newInstallation(t)
	stdout, stderr, code := i.run(append(withEnv(i.answered(), "DUQ_ENGINE_RUNTIME", nil), "CURL_DOUBLE_EMPTY=1"), "")
	if code == 0 {
		t.Fatalf("duq install exited with 0; stdout:\n%s", stdout)
	}
	if !strings.Contains(stderr, i.installedRuntime()) {
		t.Errorf("stderr %q does not name %s", stderr, i.installedRuntime())
	}
	for _, call := range i.calls() {
		if strings.Contains(call, " up ") {
			t.Errorf("the stack was started: %s", call)
		}
	}
}

// compose is the line the Docker double records for a docker compose call of the installation.
func (i *installation) compose(args string) string {
	return "compose --project-directory " + i.dir + " " + args
}

// signIn signs the engine double in, as the Docker double runs it.
func (i *installation) signIn() {
	i.t.Helper()
	if _, stderr, code := run(i.t, binary(i.t, "antigravity"), []string{"HOME=" + i.home}, "login", "--no-browser"); code != 0 {
		i.t.Fatalf("sign-in of the engine double: exit code %d; stderr: %s", code, stderr)
	}
}

// closing is the last line of a successful installation.
const closing = "Duq is installed. It has written to you in Telegram."

func TestInstallSignsASignedoutEngineIn(t *testing.T) {
	i := newInstallation(t)
	i.succeed(i.answered(), "")
	calls := i.calls()
	login := slices.Index(calls, i.compose("run --rm -T duq login"))
	up := slices.Index(calls, i.compose("up -d --wait"))
	if login < 0 || up < 0 || login > up {
		t.Errorf("calls %q, want the sign-in before the start of the stack", calls)
	}
}

func TestSignedinEngineIsNotSignedInAgain(t *testing.T) {
	i := newInstallation(t)
	i.signIn()
	i.succeed(i.answered(), "")
	if calls := i.calls(); slices.Contains(calls, i.compose("run --rm -T duq login")) {
		t.Errorf("calls %q hold the sign-in", calls)
	}
}

func TestFailedSigninFailsTheInstall(t *testing.T) {
	i := newInstallation(t)
	stdout, _, code := i.run(append(i.answered(), "DOCKER_DOUBLE_FAIL=1:duq login"), "")
	if code == 0 {
		t.Fatalf("duq install exited with 0; stdout:\n%s", stdout)
	}
	if calls := i.calls(); slices.Contains(calls, i.compose("up -d --wait")) {
		t.Errorf("calls %q hold the start of the stack", calls)
	}
}

func TestInstallStartsTheStackAndTheNode(t *testing.T) {
	i := newInstallation(t)
	stdout := i.succeed(i.answered(), "")
	want := []string{
		i.compose("run --rm -T duq login --status"),
		i.compose("run --rm -T duq login"),
		i.compose("up -d --wait"),
		i.compose("cp duq:/usr/local/bin/duq-node " + filepath.Join(i.dir, "duq-node")),
		"duq-node install --env-file " + filepath.Join(i.dir, ".env"),
	}
	if calls := i.calls(); !slices.Equal(calls, want) {
		t.Errorf("calls %q, want %q", calls, want)
	}
	if !strings.HasSuffix(stdout, closing) {
		t.Errorf("stdout does not end with %q:\n%s", closing, stdout)
	}
}

func TestFailedStackStartFailsTheInstall(t *testing.T) {
	i := newInstallation(t)
	stdout, stderr, code := i.run(append(i.answered(), "DOCKER_DOUBLE_FAIL=1:up -d --wait"), "")
	if code == 0 {
		t.Fatalf("duq install exited with 0; stdout:\n%s", stdout)
	}
	if !strings.Contains(stderr, "docker failed") {
		t.Errorf("stderr %q does not hold the output of the failed step", stderr)
	}
	for _, call := range i.calls() {
		if strings.HasPrefix(call, "duq-node") {
			t.Errorf("the node was installed: %s", call)
		}
	}
	if strings.Contains(stdout, closing) {
		t.Errorf("stdout holds the closing line:\n%s", stdout)
	}
}

func TestExtraArgumentAfterInstall(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), nil, "install", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}
