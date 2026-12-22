package provision_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/provision"
)

// shownRefusals is a screen of a sign-in that records the refusals it is shown, and fails to show each with err when
// it is not nil.
type shownRefusals struct {
	refused []string
	err     error
}

func (*shownRefusals) Ask(context.Context, string) (string, error) { return "answer", nil }

func (*shownRefusals) Check(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}

func (s *shownRefusals) Refused(_ context.Context, text string) error {
	s.refused = append(s.refused, text)
	return s.err
}

func TestARefusedAttemptIsShownAndANewOneStarts(t *testing.T) {
	t.Parallel()
	s := &shownRefusals{}
	attempts := 0
	err := provision.SignIn(t.Context(), s, func(context.Context, engineadapter.Dialogue) error {
		attempts++
		if attempts < 3 {
			return engineadapter.RefusalError{Err: errors.New("the provider refused this key")}
		}
		return nil
	})
	if err != nil || attempts != 3 {
		t.Errorf("SignIn() = %v after %d attempts; want nil after 3", err, attempts)
	}
	if want := []string{"the provider refused this key", "the provider refused this key"}; !slices.Equal(s.refused, want) {
		t.Errorf("SignIn() showed the refusals %q; want %q", s.refused, want)
	}
}

func TestAFailureThatIsNotARefusalEndsTheSignIn(t *testing.T) {
	t.Parallel()
	s := &shownRefusals{}
	failure := errors.New("the runtime showed no sign-in link within 30 seconds")
	attempts := 0
	err := provision.SignIn(t.Context(), s, func(context.Context, engineadapter.Dialogue) error {
		attempts++
		return failure
	})
	if !errors.Is(err, failure) || attempts != 1 || len(s.refused) != 0 {
		t.Errorf("SignIn() = %v after %d attempts, showing %q; want %v after one, showing none", err, attempts, s.refused, failure)
	}
}

// refusedBefore returns the login whose attempts before the attempt last are refused, and which counts its attempts in
// attempts.
func refusedBefore(last int, attempts *int) func(context.Context, engineadapter.Dialogue) error {
	return func(context.Context, engineadapter.Dialogue) error {
		*attempts++
		if *attempts < last {
			return engineadapter.RefusalError{Err: errors.New("the provider refused this key")}
		}
		return nil
	}
}

// Pipeline: The loop ends when the screen cannot show the refusal.
func TestTheLoopEndsWhenTheScreenCannotShowTheRefusal(t *testing.T) {
	t.Parallel()
	unshown := errors.New("the screen is gone")
	s := &shownRefusals{err: unshown}
	attempts := 0
	if err := provision.SignIn(t.Context(), s, refusedBefore(3, &attempts)); !errors.Is(err, unshown) || attempts != 1 {
		t.Errorf("SignIn() = %v after %d attempts; want %v after one", err, attempts, unshown)
	}
}

// Pipeline: Ten refused keys are asked ten times.
func TestTenRefusedKeysAreAskedTenTimes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := &shownRefusals{}
		attempts := 0
		start := time.Now()

		err := provision.SignIn(t.Context(), s, refusedBefore(11, &attempts))

		if err != nil || attempts != 11 || len(s.refused) != 10 {
			t.Errorf("SignIn() = %v after %d attempts, showing %d refusals; want nil after 11, showing 10", err, attempts, len(s.refused))
		}
		if passed := time.Since(start); passed != 0 {
			t.Errorf("SignIn() took %v on the fake clock; want no time", passed)
		}
	})
}
