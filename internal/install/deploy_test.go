package install_test

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
)

// unattended returns the options of a run without a terminal over the installation on the engine named engine, and
// its stack.
func unattended(t *testing.T, engine string) (install.DeployOptions, *stack) {
	t.Helper()
	o, s := installer(t, installation(engine), nil, "", io.Discard)
	return install.DeployOptions{Dir: o.Dir, Out: io.Discard, Err: io.Discard, Stack: s, Machine: s, Engines: o.Engines}, s
}

// Pipeline: An installation that needs its owner is refused with nothing replaced.
func TestAnInstallationThatNeedsItsOwnerIsRefusedWithNothingReplaced(t *testing.T) {
	t.Parallel()
	o, s := unattended(t, withRuntime)
	s.no = []string{"login"}
	before := env(t, o.Dir)

	err := install.Unattended(t.Context(), o, withRuntime)

	want := "the installation needs its owner (credential kept: true, owner paired: true, sign-in kept: false): " +
		"run the install command on a terminal"
	if err == nil || err.Error() != want {
		t.Errorf("Unattended over a signed-out engine = %v; want %q", err, want)
	}
	asked := []call{{kind: "status", args: "duq credential"}, {kind: "status", args: "duq pair"}, {kind: "status", args: "engine login"}}
	if !reflect.DeepEqual(s.calls, asked) {
		t.Errorf("Unattended ran %v; want the three statuses %v and nothing else", s.calls, asked)
	}
	if got := env(t, o.Dir); !reflect.DeepEqual(got, before) {
		t.Errorf(".env after Unattended is %v; want it unchanged, %v", got, before)
	}
}

// Pipeline: An installation that needs nobody may be installed without a terminal.
func TestAnInstallationThatNeedsNobodyMayBeInstalledWithoutATerminal(t *testing.T) {
	t.Parallel()
	o, s := unattended(t, provider)

	if err := install.Unattended(t.Context(), o, provider); err != nil {
		t.Errorf("Unattended over an installation that needs nobody = %v; want nil", err)
	}
	if want := (call{kind: "status", args: "duq login"}); len(s.calls) != 3 || s.calls[2] != want {
		t.Errorf("Unattended ran %v; want three statuses, the last %v", s.calls, want)
	}
}

// Pipeline: A question that cannot be asked ends with its error.
func TestAQuestionThatCannotBeAskedEndsWithItsError(t *testing.T) {
	t.Parallel()
	o, s := unattended(t, provider)
	failure := errors.New("exit status 2")
	s.failed = map[string]error{"status credential": failure}

	if err := install.Unattended(t.Context(), o, provider); !errors.Is(err, failure) {
		t.Errorf("Unattended with a failing status of credential = %v; want %v", err, failure)
	}
	if err := install.Unattended(t.Context(), o, "nothing"); err == nil || !strings.Contains(err.Error(), `unknown engine "nothing"`) {
		t.Errorf("Unattended on an engine that is no adapter = %v; want an error that names it", err)
	}
}

// Pipeline: A run without a terminal does not ask an engine that keeps no sign-in.
func TestARunWithoutATerminalDoesNotAskAnEngineThatKeepsNoSignIn(t *testing.T) {
	t.Parallel()
	o, s := unattended(t, keepsNone)
	withoutKeptSignIn(o.Engines)
	s.no = []string{"login"}

	if err := install.Unattended(t.Context(), o, keepsNone); err != nil {
		t.Errorf("Unattended over an engine that keeps no sign-in = %v; want nil", err)
	}
	asked := []call{{kind: "status", args: "duq credential"}, {kind: "status", args: "duq pair"}}
	if !reflect.DeepEqual(s.calls, asked) {
		t.Errorf("Unattended ran %v; want the two statuses %v and nothing else", s.calls, asked)
	}

	s.no = []string{"pair"}
	want := "the installation needs its owner (credential kept: true, owner paired: false): run the install command on a terminal"
	if err := install.Unattended(t.Context(), o, keepsNone); err == nil || err.Error() != want {
		t.Errorf("Unattended over an engine that keeps no sign-in, without an owner = %v; want %q", err, want)
	}
}

// Pipeline: The image of a commit is the repository of DUQ_IMAGE under the tag of the commit.
func TestTheImageOfACommitIsTheRepositoryOfTheImageUnderTheTagOfTheCommit(t *testing.T) {
	t.Parallel()
	for image, want := range map[string]string{
		"registry.example/owner/duq:latest": "registry.example/owner/duq:abc123",
		"localhost:5000/duq:v1":             "localhost:5000/duq:abc123",
		"duq:1":                             "duq:abc123",
	} {
		if got, err := install.CommitImage(image, "abc123"); err != nil || got != want {
			t.Errorf("CommitImage(%q) = %q, %v; want %q", image, got, err, want)
		}
	}
}

// Pipeline: An image that is not a repository and a tag is refused.
func TestAnImageThatIsNotARepositoryAndATagIsRefused(t *testing.T) {
	t.Parallel()
	digest := "@sha256:" + strings.Repeat("0123456789abcdef", 4)
	for _, image := range []string{
		"registry.example/owner/duq",
		"localhost:5000/duq",
		"registry.example/owner/duq" + digest,
		"registry.example/owner/duq:1" + digest,
	} {
		want := `DUQ_IMAGE: does not end in :<tag>: "` + image + `"`
		if got, err := install.CommitImage(image, "abc123"); err == nil || err.Error() != want {
			t.Errorf("CommitImage(%q) = %q, %v; want the error %q", image, got, err, want)
		}
	}
}

// Pipeline: An image or a commit that is no reference is refused by name.
func TestAnImageOrACommitThatIsNoReferenceIsRefusedByName(t *testing.T) {
	t.Parallel()
	if got, err := install.CommitImage("registry.example/Duq:1", "abc123"); err == nil ||
		!strings.HasPrefix(err.Error(), `DUQ_IMAGE: "registry.example/Duq:1": `) {
		t.Errorf("CommitImage of an image that is no reference = %q, %v; want an error that names DUQ_IMAGE and the image", got, err)
	}
	if got, err := install.CommitImage("duq:1", "no tag"); err == nil || !strings.HasPrefix(err.Error(), `the commit "no tag": `) {
		t.Errorf("CommitImage of a commit that is no tag = %q, %v; want an error that names the commit", got, err)
	}
}
