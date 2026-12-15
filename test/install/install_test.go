//go:build install

// Package install runs install.sh as root on the machine, as the pipeline does on every push before it publishes the
// image as latest. The build tag keeps it out of "go test ./...", because it installs a system service.
package install

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/test/doubles/telegram"
)

// owner is the Telegram user of the installation, given to the installer in its environment.
const owner = 4242

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// command runs a program and fails the test unless it exits with 0; its output goes to the test's output.
func command(t *testing.T, env []string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = t.Output(), t.Output()
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s %s: %v", name, strings.Join(args, " "), err)
	}
}

// output runs a program and returns its standard output; it fails the test unless the program exits with 0.
func output(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		t.Fatalf("%s %s: %v", name, strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

// engineDouble builds the engine double without the C library, so that it runs in the core's image.
func engineDouble(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "runtime")
	build := exec.Command("go", "build", "-o", path, "./test/doubles/antigravity")
	build.Dir = repoRoot(t)
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build of the engine double: %v\n%s", err, out)
	}
	return path
}

// nodeVersion asks the core of the installation for the node server and returns its version.
func nodeVersion(t *testing.T) string {
	t.Helper()
	resp, err := http.Get("http://127.0.0.1:8080/nodes/server")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	var body struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Version
}

// TestInstallScriptInstallsDuqOnACleanMachine needs DUQ_IMAGE in its environment: the image of the commit, pushed.
func TestInstallScriptInstallsDuqOnACleanMachine(t *testing.T) {
	image := os.Getenv("DUQ_IMAGE")
	if image == "" {
		t.Fatal("DUQ_IMAGE names no image")
	}
	revision := image[strings.LastIndex(image, ":")+1:]
	dir := filepath.Join(t.TempDir(), "duq")
	tg := telegram.Start(t, "0.0.0.0:0")
	gateway := output(t, "docker", "network", "inspect", "bridge", "--format", "{{range .IPAM.Config}}{{.Gateway}}{{end}}")
	env := append(os.Environ(),
		"DUQ_DIR="+dir,
		"DUQ_TELEGRAM_API_URL=http://"+net.JoinHostPort(gateway, tg.Port()),
		"DUQ_TELEGRAM_OWNER_ID="+strconv.Itoa(owner),
		"DUQ_ENGINE=antigravity",
		"DUQ_ENGINE_RUNTIME="+engineDouble(t),
		"DUQ_TELEGRAM_BOT_TOKEN=1:test-token-test-token-test-token-te",
	)
	t.Cleanup(func() {
		command(t, os.Environ(), "docker", "compose", "--project-directory", dir, "down", "-v")
		command(t, os.Environ(), "systemctl", "disable", "--now", "duq-node")
		if err := os.Remove("/etc/systemd/system/duq-node.service"); err != nil {
			t.Error(err)
		}
		command(t, os.Environ(), "systemctl", "daemon-reload")
	})
	script := filepath.Join(repoRoot(t), "install.sh")
	command(t, env, "sh", script)

	if msg := <-tg.Sent(); msg.ChatID != owner || msg.Text != "Duq is installed and ready. Write to me here." {
		t.Errorf("sent %+v, want the greeting to the chat %d", msg, owner)
	}
	tg.Add(telegram.Text(owner, owner, "private", "hello"))
	if msg := <-tg.Sent(); msg.ChatID != owner || msg.Text != "echo: hello" {
		t.Errorf("sent %+v, want %q to the chat %d", msg, "echo: hello", owner)
	}
	if got := nodeVersion(t); got != revision {
		t.Errorf("GET /nodes/server answered the version %q, want %q", got, revision)
	}

	before, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	command(t, env, "sh", script)
	after, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("the second run changed .env from\n%s\nto\n%s", before, after)
	}
}
