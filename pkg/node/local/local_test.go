package local_test

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
	"github.com/duq-ecosystem/duq/pkg/node"
	"github.com/duq-ecosystem/duq/pkg/node/local"
)

// Pipeline: Shared node library parses invites, claims credentials, and provides scoped local files and actions
func TestPipelineSharedNodeLibraryAndLocalHelpers(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		raw        string
		wantOrigin string
		wantToken  string
		wantErr    bool
	}{
		{
			raw:        "duq://pair?origin=https%3A%2F%2Fduq.example.com%2F&token=tok123",
			wantOrigin: "https://duq.example.com",
			wantToken:  "tok123",
		},
		{
			raw:        "https://duq.example.com/node-install/tok456/android",
			wantOrigin: "https://duq.example.com",
			wantToken:  "tok456",
		},
		{raw: "", wantErr: true},
		{raw: "not-a-link", wantErr: true},
	} {
		got, err := node.ParseInvite(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseInvite(%q) = %+v, want error", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseInvite(%q) = %v", tc.raw, err)
		}
		if got.Origin != tc.wantOrigin || got.Token != tc.wantToken {
			t.Errorf("ParseInvite(%q) = %+v, want origin=%q token=%q", tc.raw, got, tc.wantOrigin, tc.wantToken)
		}
	}

	validKey := strings.Repeat("ab", 32)
	claimBody := strings.Join([]string{
		"phone-1",
		"duq.example.com:9090",
		validKey,
		"pin-value",
		"My Phone",
		"https://duq.example.com",
		"11111111-1111-4111-8111-111111111111",
	}, "\n") + "\n"
	claimed, err := node.Claim(t.Context(), func(_ context.Context, claimURL string) (int, io.ReadCloser, error) {
		if !strings.HasSuffix(claimURL, "/node-install/tok1/claim") {
			t.Errorf("unexpected claim URL: %s", claimURL)
		}
		return http.StatusOK, io.NopCloser(strings.NewReader(claimBody)), nil
	}, "https://duq.example.com/", "tok1")
	if err != nil {
		t.Fatalf("Claim() = %v", err)
	}
	if claimed.Name != "phone-1" || claimed.Key != validKey || claimed.ID != "11111111-1111-4111-8111-111111111111" {
		t.Errorf("Claim() = %+v", claimed)
	}

	root := t.TempDir()
	files := local.NewFiles(root)
	if _, err := files.OpenWrite("../escape.txt", 0o600, true, 0); err == nil {
		t.Errorf("OpenWrite(../escape.txt) = nil, want error")
	}
	wh, err := files.OpenWrite("sub/hello.txt", 0o600, true, 0)
	if err != nil {
		t.Fatalf("OpenWrite(sub/hello.txt) = %v", err)
	}
	if _, err := wh.Write([]byte("hello local")); err != nil {
		t.Fatalf("Write() = %v", err)
	}
	if err := wh.Commit(); err != nil {
		t.Fatalf("Commit() = %v", err)
	}
	rc, size, _, err := files.OpenRead(filepath.Join(root, "sub", "hello.txt"))
	if err != nil {
		t.Fatalf("OpenRead() = %v", err)
	}
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll() = %v", err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if size != 11 || string(data) != "hello local" {
		t.Errorf("OpenRead() = %q (%d), want hello local", string(data), size)
	}

	actions := local.NewActions(root)
	dirRes, err := actions.ListDir(t.Context(), "", true, 100)
	if err != nil {
		t.Fatalf("ListDir() = %v", err)
	}
	if dirRes.RootPath != root || len(dirRes.Entries) == 0 {
		t.Errorf("ListDir() = %+v, want root=%q with entries", dirRes, root)
	}

	secStore := secretstest.New()
	_, pin, err := tunneltls.EnsureCert(t.Context(), secStore)
	if err != nil {
		t.Fatalf("EnsureCert() = %v", err)
	}
	creds, err := local.ClientCredentials(pin)
	if err != nil {
		t.Errorf("ClientCredentials(valid) = %v", err)
	}
	if opts := local.DialOptions(creds); len(opts) < 7 {
		t.Errorf("DialOptions() len = %d, want >= 7", len(opts))
	}
	if kp := local.KeepaliveParams(); kp.Time != 15*time.Second || kp.Timeout != 5*time.Second || !kp.PermitWithoutStream {
		t.Errorf("KeepaliveParams() = %+v, want 15s/5s/PermitWithoutStream=true", kp)
	}
	if _, err := local.ClientCredentials("bad-pin"); err == nil {
		t.Errorf("ClientCredentials(bad-pin) = nil, want error")
	}
}

// Pipeline: Scoped local actions resolve relative directory and workdir paths within FilesRoot
func TestPipelineScopedLocalActionsResolveRelativePathsWithinFilesRoot(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("EvalSymlinks() = %v", err)
	}
	files := local.NewFiles(root)
	if _, _, _, err := files.OpenRead("   "); err == nil {
		t.Fatal("OpenRead(empty) = nil, want error")
	}
	for _, relFile := range []string{"photos/2026/a.jpg", "photos/2026/nested/b.jpg"} {
		wh, wErr := files.OpenWrite(relFile, 0o600, true, 0)
		if wErr != nil {
			t.Fatalf("OpenWrite(%q) = %v", relFile, wErr)
		}
		if _, wErr := wh.Write([]byte(relFile)); wErr != nil {
			t.Fatalf("Write(%q) = %v", relFile, wErr)
		}
		if wErr := wh.Commit(); wErr != nil {
			t.Fatalf("Commit(%q) = %v", relFile, wErr)
		}
	}

	actions := local.NewActions(root)
	wantPhotosDir := filepath.Join(root, "photos", "2026")

	// Relative subdirectory resolves inside FilesRoot rather than process CWD.
	subRes, err := actions.ListDir(t.Context(), "photos/2026", true, 100)
	if err != nil {
		t.Fatalf("ListDir(photos/2026) = %v", err)
	}
	if subRes.RootPath != wantPhotosDir || len(subRes.Entries) != 3 {
		t.Fatalf("ListDir(photos/2026) = %+v, want root=%q and 3 entries", subRes, wantPhotosDir)
	}

	// "." resolves cleanly to FilesRoot.
	dotRes, err := actions.ListDir(t.Context(), ".", false, 100)
	if err != nil || dotRes.RootPath != root {
		t.Fatalf("ListDir(.) = (%+v, %v), want root=%q", dotRes, err, root)
	}

	// Relative traversal escaping FilesRoot is rejected in both ListDir and ExecCommand.
	for _, bad := range []string{"../escape", "photos/../../escape"} {
		if _, err := actions.ListDir(t.Context(), bad, false, 10); err == nil || !strings.Contains(err.Error(), "escapes root") {
			t.Fatalf("ListDir(%q) = %v, want escapes root error", bad, err)
		}
		if _, err := actions.ExecCommand(t.Context(), "pwd", bad, 5); err == nil || !strings.Contains(err.Error(), "escapes root") {
			t.Fatalf("ExecCommand(workdir=%q) = %v, want escapes root error", bad, err)
		}
	}

	// ExecCommand resolves empty and non-empty relative workdirs inside FilesRoot.
	execRoot, err := actions.ExecCommand(t.Context(), "pwd", "", 5)
	if err != nil || execRoot.ExitCode != 0 || strings.TrimSpace(execRoot.Stdout) != root {
		t.Fatalf("ExecCommand(workdir='') = (%+v, %v), want pwd=%q", execRoot, err, root)
	}
	execSub, err := actions.ExecCommand(t.Context(), "pwd", "photos/2026", 5)
	if err != nil || execSub.ExitCode != 0 || strings.TrimSpace(execSub.Stdout) != wantPhotosDir {
		t.Fatalf("ExecCommand(workdir='photos/2026') = (%+v, %v), want pwd=%q", execSub, err, wantPhotosDir)
	}

	// Unscoped actions (root == "") continue to accept explicit paths cleanly.
	unscoped := local.NewActions("")
	absRes, err := unscoped.ListDir(t.Context(), wantPhotosDir, false, 10)
	if err != nil || absRes.RootPath != wantPhotosDir {
		t.Fatalf("unscoped ListDir(%q) = (%+v, %v)", wantPhotosDir, absRes, err)
	}
}
