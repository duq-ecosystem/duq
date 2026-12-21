package install_test

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
)

// The lines a plain screen asks for the public address and whether Duq serves it itself with.
const (
	addressPrompt = "Public address of Duq (https://<domain>, or empty for none): "
	edgePrompt    = "Does Duq serve this address itself? [1-2]: "
)

// installed runs the installer on the installation existing with answers, and returns the variables it wrote, what it
// printed, and its error.
func installed(t *testing.T, existing map[string]string, answers string) (map[string]string, string, error) {
	t.Helper()
	var out strings.Builder
	o, _ := installer(t, existing, nil, answers, &out)
	err := install.Run(t.Context(), o)
	return env(t, o.Dir), out.String(), err
}

func TestAnEmptyAddressAsksNothingMore(t *testing.T) {
	t.Parallel()
	values, printed, err := installed(t, with(installation(provider), "DUQ_PUBLIC_EDGE", "true"), "\n")
	if err != nil {
		t.Fatal(err)
	}
	if values["DUQ_PUBLIC_URL"] != "" || values["DUQ_PUBLIC_EDGE"] != "false" {
		t.Errorf("DUQ_PUBLIC_URL is %q and DUQ_PUBLIC_EDGE %q, want empty and false", values["DUQ_PUBLIC_URL"], values["DUQ_PUBLIC_EDGE"])
	}
	if printed != addressPrompt+"Duq is installed.\n" {
		t.Errorf("printed %q, want the one question %q", printed, addressPrompt)
	}
}

func TestADeploymentAsksNobodyAndKeepsTheInstallationWithoutAnAddress(t *testing.T) {
	t.Parallel()
	existing := installation(provider)
	delete(existing, "DUQ_PUBLIC_URL")
	delete(existing, "DUQ_PUBLIC_EDGE")
	values, _, err := installed(t, existing, "")
	if err != nil {
		t.Fatal(err)
	}
	if url, ok := values["DUQ_PUBLIC_URL"]; !ok || url != "" || values["DUQ_PUBLIC_EDGE"] != "false" {
		t.Errorf("DUQ_PUBLIC_URL is %q (%v) and DUQ_PUBLIC_EDGE %q, want empty and false", url, ok, values["DUQ_PUBLIC_EDGE"])
	}
}

func TestAnInstallationWithoutAnAddressIsAskedAtTheNextRun(t *testing.T) {
	t.Parallel()
	values, printed, err := installed(t, installation(provider), "https://duq.example\n2\n")
	if err != nil {
		t.Fatal(err)
	}
	if values["DUQ_PUBLIC_URL"] != "https://duq.example" {
		t.Errorf("DUQ_PUBLIC_URL is %q, want https://duq.example", values["DUQ_PUBLIC_URL"])
	}
	if strings.Count(printed, addressPrompt) != 1 || strings.Count(printed, edgePrompt) != 1 || strings.Count(printed, "?") != 1 {
		t.Errorf("printed %q, want the question of the address and the question of the edge once each and no other", printed)
	}
}

func TestAnInstallationWithAnAddressIsNotAsked(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_PUBLIC_URL", "https://duq.example", "DUQ_PUBLIC_EDGE", "true")
	values, printed, err := installed(t, existing, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(printed, "?") || values["DUQ_PUBLIC_URL"] != "https://duq.example" || values["DUQ_PUBLIC_EDGE"] != "true" {
		t.Errorf("printed %q, DUQ_PUBLIC_URL %q, DUQ_PUBLIC_EDGE %q; want nothing asked and both kept", printed,
			values["DUQ_PUBLIC_URL"], values["DUQ_PUBLIC_EDGE"])
	}
}

func TestAChoiceThatIsNeitherTrueNorFalseStopsTheInstaller(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_PUBLIC_URL", "https://duq.example", "DUQ_PUBLIC_EDGE", "yes")
	if _, _, err := installed(t, existing, ""); err == nil || !strings.Contains(err.Error(), "DUQ_PUBLIC_EDGE") {
		t.Errorf("the installer ends with %v, want an error that names DUQ_PUBLIC_EDGE", err)
	}
}

func TestAnAddressThatIsNotOneIsAskedForAgain(t *testing.T) {
	t.Parallel()
	values, printed, err := installed(t, installation(provider), "duq.example\nhttps://duq.example/x\nhttps://duq.example\n1\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(printed, addressPrompt); got != 3 || values["DUQ_PUBLIC_URL"] != "https://duq.example" {
		t.Errorf("the address was asked %d times and DUQ_PUBLIC_URL is %q, want 3 and https://duq.example", got, values["DUQ_PUBLIC_URL"])
	}
}

func TestTheOwnersWebServerIsToldWhereToForward(t *testing.T) {
	t.Parallel()
	values, printed, err := installed(t, installation(provider), "https://duq.example\n2\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := edgePrompt + "Forward https://duq.example/oauth/ to http://127.0.0.1:8081\n"; !strings.Contains(printed, want) {
		t.Errorf("printed %q, want %q", printed, want)
	}
	if values["DUQ_PUBLIC_EDGE"] != "false" || strings.Contains(values["COMPOSE_PROFILES"], "edge") {
		t.Errorf("DUQ_PUBLIC_EDGE is %q and COMPOSE_PROFILES %q, want false and no edge", values["DUQ_PUBLIC_EDGE"], values["COMPOSE_PROFILES"])
	}
}

func TestTheEdgeIsInTheStackWhenDuqServesTheAddress(t *testing.T) {
	t.Parallel()
	values, _, err := installed(t, installation(withRuntime), "https://duq.example\n1\n")
	if err != nil {
		t.Fatal(err)
	}
	if values["COMPOSE_PROFILES"] != "runtime,edge" || values["DUQ_PUBLIC_HOST"] != "duq.example" {
		t.Errorf("COMPOSE_PROFILES is %q and DUQ_PUBLIC_HOST %q, want runtime,edge and duq.example",
			values["COMPOSE_PROFILES"], values["DUQ_PUBLIC_HOST"])
	}
}

// The questions of the public address are asked once, before any variable is resolved, and both variables are read
// from their answers: the order the variables are resolved in changes neither.
func TestTheAnswersOfThePublicAddressDoNotDependOnTheirOrder(t *testing.T) {
	t.Parallel()
	values, printed, err := installed(t, installation(provider), "https://duq.example\n1\n")
	if err != nil {
		t.Fatal(err)
	}
	if values["DUQ_PUBLIC_URL"] != "https://duq.example" || values["DUQ_PUBLIC_EDGE"] != "true" {
		t.Errorf("DUQ_PUBLIC_URL is %q and DUQ_PUBLIC_EDGE %q, want https://duq.example and true",
			values["DUQ_PUBLIC_URL"], values["DUQ_PUBLIC_EDGE"])
	}
	if strings.Count(printed, addressPrompt) != 1 || strings.Count(printed, edgePrompt) != 1 {
		t.Errorf("printed %q, want each question once", printed)
	}
}
