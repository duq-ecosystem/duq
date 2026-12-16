package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// git runs git in dir with a fixed test identity and returns its trimmed standard output.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

// deployCheckout makes an origin repository whose master holds this repository's deploy/deploy.sh, executable, and
// whose branch side has one more commit, clones it, and returns the clone and the hash of that commit.
func deployCheckout(t *testing.T) (checkout, side string) {
	t.Helper()
	script, err := os.ReadFile(filepath.Join(repoRoot, "deploy", "deploy.sh"))
	if err != nil {
		t.Fatal(err)
	}
	origin := t.TempDir()
	git(t, origin, "init", "--initial-branch=master")
	if err := os.Mkdir(filepath.Join(origin, "deploy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(origin, "deploy", "deploy.sh"), script, 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, origin, "add", "--chmod=+x", ".")
	git(t, origin, "commit", "-m", "master")
	git(t, origin, "switch", "--create", "side")
	git(t, origin, "commit", "--allow-empty", "-m", "side")
	side = git(t, origin, "rev-parse", "HEAD")
	git(t, origin, "switch", "master")
	checkout = filepath.Join(t.TempDir(), "checkout")
	git(t, filepath.Dir(checkout), "clone", origin, checkout)
	return checkout, side
}

// runDeploy runs the checkout's deploy/deploy.sh with arg, checks that the checkout's head is unchanged, and returns the
// script's standard error and exit code.
func runDeploy(t *testing.T, checkout, arg string) (stderr string, code int) {
	t.Helper()
	head := git(t, checkout, "rev-parse", "HEAD")
	_, stderr, code = run(t, filepath.Join(checkout, "deploy", "deploy.sh"), []string{"PATH=" + os.Getenv("PATH")}, arg)
	if got := git(t, checkout, "rev-parse", "HEAD"); got != head {
		t.Errorf("head %s, want %s", got, head)
	}
	return stderr, code
}

func TestDeploymentRefusesAnArgumentThatIsNotAHash(t *testing.T) {
	checkout, _ := deployCheckout(t)
	stderr, code := runDeploy(t, checkout, "id; reboot")
	if want := "deploy: not a commit hash\n"; code != 2 || stderr != want {
		t.Errorf("exit code %d, stderr %q; want 2 and %q", code, stderr, want)
	}
}

func TestDeploymentRefusesACommitThatIsNotOnMaster(t *testing.T) {
	checkout, side := deployCheckout(t)
	stderr, code := runDeploy(t, checkout, side)
	if want := "deploy: not a commit of master\n"; code != 2 || !strings.HasSuffix(stderr, want) {
		t.Errorf("exit code %d, stderr %q; want 2 and stderr ending with %q", code, stderr, want)
	}
}
