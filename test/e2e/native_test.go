package e2e

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// acceptedKey is the API key the chat API double of a native world accepts.
const acceptedKey = "k-1"

// chatAPI is a running double of a model provider's chat completion API.
type chatAPI struct {
	t   *testing.T
	url string
	// keys is the file of the keys the double accepts.
	keys string
}

// startChatAPI starts the chat API double accepting acceptedKey. The double is killed at the end of the test.
func startChatAPI(t *testing.T) *chatAPI {
	t.Helper()
	api := &chatAPI{t: t, keys: filepath.Join(t.TempDir(), "keys")}
	api.accept(acceptedKey)
	cmd := exec.Command(binary(t, "chatapi"))
	cmd.Env = []string{"CHATAPI_KEYS=" + api.keys}
	cmd.Stderr = t.Output()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cmd.Process.Kill(); err != nil {
			t.Error(err)
		}
		var exitErr *exec.ExitError
		if err := cmd.Wait(); !errors.As(err, &exitErr) {
			t.Errorf("the chat API double ended with %v, want the kill", err)
		}
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("the chat API double printed %q: %v", line, err)
	}
	var ok bool
	if api.url, ok = strings.CutPrefix(strings.TrimSuffix(line, "\n"), "listening "); !ok {
		t.Fatalf("the chat API double printed %q first", line)
	}
	return api
}

// accept makes the double accept only the keys.
func (api *chatAPI) accept(keys ...string) {
	api.t.Helper()
	if err := os.WriteFile(api.keys, []byte(strings.Join(keys, "\n")+"\n"), 0o600); err != nil {
		api.t.Fatal(err)
	}
}

// newNativeWorld returns a world whose core runs the engine native with the model, against the chat API double, with
// the engine signed out and the core not started.
func newNativeWorld(t *testing.T, model string) (*world, *chatAPI) {
	t.Helper()
	api := startChatAPI(t)
	w := newSignedOutWorld(t)
	for key, value := range map[string]string{
		"DUQ_ENGINE":         "native",
		"DUQ_ENGINE_MODEL":   model,
		"DUQ_ENGINE_COMMAND": "/dev/null",
		"DUQ_ENGINE_URL":     api.url,
	} {
		w.coreEnv = withEnv(w.coreEnv, key, ptr(value))
	}
	return w, api
}

// login runs duq login with the world's configuration and the input, and returns its standard output and exit code.
func (w *world) login(input string) (stdout string, code int) {
	w.t.Helper()
	p := startWithInput(w.t, binary(w.t, "duq"), w.coreEnv, strings.NewReader(input), "login")
	lines, code := p.exit()
	return strings.Join(lines, "\n"), code
}

// loginStatus runs duq login --status with the world's configuration and returns its exit code.
func (w *world) loginStatus() int {
	w.t.Helper()
	_, _, code := run(w.t, binary(w.t, "duq"), w.coreEnv, "login", "--status")
	return code
}

// runningNative returns a native world with the model whose engine is signed in with acceptedKey and whose core has
// greeted its owner.
func runningNative(t *testing.T, model string) (*world, *chatAPI) {
	t.Helper()
	w, api := newNativeWorld(t, model)
	if stdout, code := w.login(acceptedKey + "\n"); code != 0 {
		t.Fatalf("duq login exited with %d:\n%s", code, stdout)
	}
	w.startCore()
	w.expect(greeting)
	return w, api
}

func TestLoginKeepsAnAcceptedKey(t *testing.T) {
	w, _ := newNativeWorld(t, "deepseek-flash")
	if stdout, code := w.login(acceptedKey + "\n"); code != 0 {
		t.Fatalf("duq login exited with %d:\n%s", code, stdout)
	}
	if code := w.loginStatus(); code != 0 {
		t.Errorf("duq login --status exited with %d, want 0", code)
	}
	info, err := os.Stat(filepath.Join(envValue(t, w.coreEnv, "DUQ_ENGINE_DIR"), "key"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the file key has the mode %v, want 0600", info.Mode().Perm())
	}
}

func TestRefusedKeyIsAskedAgain(t *testing.T) {
	w, _ := newNativeWorld(t, "deepseek-flash")
	stdout, code := w.login("wrong\n" + acceptedKey + "\n")
	if code != 0 {
		t.Fatalf("duq login exited with %d:\n%s", code, stdout)
	}
	if n := strings.Count(stdout, "The provider refused this key."); n != 1 {
		t.Errorf("duq login printed the refusal %d times, want 1:\n%s", n, stdout)
	}
}

func TestEngineWithARevokedKeyIsSignedOut(t *testing.T) {
	w, api := newNativeWorld(t, "deepseek-flash")
	if stdout, code := w.login(acceptedKey + "\n"); code != 0 {
		t.Fatalf("duq login exited with %d:\n%s", code, stdout)
	}
	api.accept("k-2")
	if code := w.loginStatus(); code != 1 {
		t.Errorf("duq login --status exited with %d, want 1", code)
	}
}

func TestCoreAnswersThroughTheNativeEngine(t *testing.T) {
	w, _ := runningNative(t, "deepseek-flash")
	w.send("hello")
	w.expect("echo: hello")
	replied := ofType(w.events(), "model.replied")
	if len(replied) != 1 {
		t.Fatalf("the journal holds %d model.replied, want 1", len(replied))
	}
	assertJSON(t, "the message", field(t, replied[0], "message"),
		`{"role":"assistant","parts":[{"type":"reasoning","content":"thinking: hello"},{"type":"text","content":"echo: hello"}]}`)
	assertJSON(t, "the usage", field(t, replied[0], "usage"), `{"input_tokens":100,"output_tokens":10}`)
	assertJSON(t, "the session", field(t, replied[0], "session"), `""`)
}

func TestNativeEngineNamesTheModelOfTheConfiguration(t *testing.T) {
	w, _ := runningNative(t, "m-1")
	w.send("!model")
	w.expect("echo: m-1")
}

func TestUsedupBalanceIsNamed(t *testing.T) {
	w, _ := runningNative(t, "deepseek-flash")
	w.send("!balance")
	w.expect("Turn failed: the model provider's balance is used up.")
}

func TestProviderErrorIsShownWithItsMessage(t *testing.T) {
	w, _ := runningNative(t, "deepseek-flash")
	w.send("!fail")
	w.expect("Turn failed: the model provider answered 500: the double failed the call")
}
