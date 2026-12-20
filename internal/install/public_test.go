package install

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// withoutAddress returns the variables of an installation on an engine without a runtime whose .env holds no public
// address.
func withoutAddress(t *testing.T) map[string]string {
	t.Helper()
	_, _, without := engines(t)
	existing := installation(without, providerURL, noRuntime)
	existing["DUQ_PUBLIC_URL"] = ""
	existing["DUQ_PUBLIC_EDGE"] = "false"
	return existing
}

// configuredOn writes the configuration of the installation existing on a plain screen that reads answers, and
// returns the written variables, what was printed, and the error.
func configuredOn(t *testing.T, existing map[string]string, answers string) (map[string]string, string, error) {
	t.Helper()
	var out strings.Builder
	o := Options{
		Screen: screen.Plain(strings.NewReader(answers), &out, &out),
		Out:    &out,
		Env:    func(string) (string, bool) { return "", false },
	}
	text, err := configure(t.Context(), o, existing)
	return parseEnv(text), out.String(), err
}

// edgePrompt is the line a plain screen asks whether Duq serves its public address itself with.
const edgePrompt = "Does Duq serve this address itself? [1-2]: "

func TestAnEmptyAddressAsksNothingMore(t *testing.T) {
	t.Parallel()
	existing := withoutAddress(t)
	existing["DUQ_PUBLIC_EDGE"] = "true"
	values, printed, err := configuredOn(t, existing, "\n")
	if err != nil {
		t.Fatal(err)
	}
	if values["DUQ_PUBLIC_URL"] != "" || values["DUQ_PUBLIC_EDGE"] != "false" {
		t.Errorf("DUQ_PUBLIC_URL is %q and DUQ_PUBLIC_EDGE %q, want empty and false", values["DUQ_PUBLIC_URL"],
			values["DUQ_PUBLIC_EDGE"])
	}
	if printed != addressPrompt {
		t.Errorf("printed %q, want the one question %q", printed, addressPrompt)
	}
}

func TestADeploymentAsksNobodyAndKeepsTheInstallationWithoutAnAddress(t *testing.T) {
	t.Parallel()
	existing := withoutAddress(t)
	delete(existing, "DUQ_PUBLIC_URL")
	delete(existing, "DUQ_PUBLIC_EDGE")
	values, _, err := configuredOn(t, existing, "")
	if err != nil {
		t.Fatal(err)
	}
	if url, ok := values["DUQ_PUBLIC_URL"]; !ok || url != "" || values["DUQ_PUBLIC_EDGE"] != "false" {
		t.Errorf("DUQ_PUBLIC_URL is %q (%v) and DUQ_PUBLIC_EDGE %q, want empty and false", url, ok, values["DUQ_PUBLIC_EDGE"])
	}
}

func TestAnInstallationWithoutAnAddressIsAskedAtTheNextRun(t *testing.T) {
	t.Parallel()
	values, printed, err := configuredOn(t, withoutAddress(t), "https://duq.example\n2\n")
	if err != nil {
		t.Fatal(err)
	}
	if values["DUQ_PUBLIC_URL"] != "https://duq.example" {
		t.Errorf("DUQ_PUBLIC_URL is %q, want https://duq.example", values["DUQ_PUBLIC_URL"])
	}
	if strings.Count(printed, addressPrompt) != 1 || strings.Count(printed, edgePrompt) != 1 ||
		strings.Count(printed, "?") != 1 {
		t.Errorf("printed %q, want the question of the address and the question of the edge once each and no other", printed)
	}
}

func TestAnInstallationWithAnAddressIsNotAsked(t *testing.T) {
	t.Parallel()
	existing := withoutAddress(t)
	existing["DUQ_PUBLIC_URL"] = "https://duq.example"
	existing["DUQ_PUBLIC_EDGE"] = "true"
	values, printed, err := configuredOn(t, existing, "")
	if err != nil {
		t.Fatal(err)
	}
	if printed != "" || values["DUQ_PUBLIC_URL"] != "https://duq.example" || values["DUQ_PUBLIC_EDGE"] != "true" {
		t.Errorf("printed %q, DUQ_PUBLIC_URL %q, DUQ_PUBLIC_EDGE %q; want nothing asked and both kept", printed,
			values["DUQ_PUBLIC_URL"], values["DUQ_PUBLIC_EDGE"])
	}
}

func TestAChoiceThatIsNeitherTrueNorFalseStopsTheInstaller(t *testing.T) {
	t.Parallel()
	existing := withoutAddress(t)
	existing["DUQ_PUBLIC_URL"] = "https://duq.example"
	existing["DUQ_PUBLIC_EDGE"] = "yes"
	if _, _, err := configuredOn(t, existing, ""); err == nil || !strings.Contains(err.Error(), "DUQ_PUBLIC_EDGE") {
		t.Errorf("the installer ends with %v, want an error that names DUQ_PUBLIC_EDGE", err)
	}
}

func TestAnAddressThatIsNotOneIsAskedForAgain(t *testing.T) {
	t.Parallel()
	values, printed, err := configuredOn(t, withoutAddress(t), "duq.example\nhttps://duq.example/x\nhttps://duq.example\n1\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(printed, addressPrompt); got != 3 {
		t.Errorf("the address was asked %d times, want 3; printed %q", got, printed)
	}
	if values["DUQ_PUBLIC_URL"] != "https://duq.example" {
		t.Errorf("DUQ_PUBLIC_URL is %q, want https://duq.example", values["DUQ_PUBLIC_URL"])
	}
}

func TestTheOwnersWebServerIsToldWhereToForward(t *testing.T) {
	t.Parallel()
	values, printed, err := configuredOn(t, withoutAddress(t), "https://duq.example\n2\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := "Forward https://duq.example/oauth/ to http://127.0.0.1:8081\n"; !strings.HasSuffix(printed, want) {
		t.Errorf("printed %q, want it to end with %q", printed, want)
	}
	if values["DUQ_PUBLIC_EDGE"] != "false" || strings.Contains(values["COMPOSE_PROFILES"], "edge") {
		t.Errorf("DUQ_PUBLIC_EDGE is %q and COMPOSE_PROFILES %q, want false and no edge", values["DUQ_PUBLIC_EDGE"],
			values["COMPOSE_PROFILES"])
	}
}
