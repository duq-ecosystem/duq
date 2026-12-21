package compose

import (
	"errors"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
)

func TestADialogueOnATerminalHasATerminalOfItsKind(t *testing.T) {
	t.Parallel()
	for terminal, want := range map[bool]string{
		false: "compose --project-directory /srv/duq --progress quiet run --rm -T duq login",
		true:  "compose --project-directory /srv/duq --progress quiet run --rm -e TERM duq login",
	} {
		if got := strings.Join(oneOff("/srv/duq", terminal, "duq", "login"), " "); got != want {
			t.Errorf("on a terminal %t the command is %q, want %q", terminal, got, want)
		}
	}
}

func TestAStatusIsYesForZeroNoForOneAndAnErrorOtherwise(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		err  error
		yes  bool
		fail bool
	}{{nil, true, false}, {exitError(1), false, false}, {exitError(2), false, true}, {errors.New("no docker"), false, true}} {
		yes, err := answer(c.err)
		if yes != c.yes || (err != nil) != c.fail {
			t.Errorf("the end %v reads as %t, %v; want %t and an error %t", c.err, yes, err, c.yes, c.fail)
		}
	}
}

func TestADialogueStoppedByCtrlCIsInterrupted(t *testing.T) {
	t.Parallel()
	if err := ended(exitError(interrupted)); !errors.Is(err, install.ErrDialogueInterrupted) {
		t.Errorf("the exit status 130 reads as %v, want ErrDialogueInterrupted", err)
	}
	if err := ended(exitError(1)); !errors.Is(err, exitError(1)) {
		t.Errorf("the exit status 1 reads as %v, want itself", err)
	}
}
