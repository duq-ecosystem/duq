package provision_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/provision"
)

// shownRefusals is a screen of a sign-in that records the refusals it is shown.
type shownRefusals struct {
	refused []string
}

func (*shownRefusals) Ask(context.Context, string) (string, error) { return "answer", nil }

func (*shownRefusals) Check(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}

func (s *shownRefusals) Refused(_ context.Context, text string) error {
	s.refused = append(s.refused, text)
	return nil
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
		t.Fatalf("the sign-in ended with %v after %d attempts, want success after 3", err, attempts)
	}
	if want := []string{"the provider refused this key", "the provider refused this key"}; !slices.Equal(s.refused, want) {
		t.Errorf("the screen was shown %q, want %q", s.refused, want)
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
		t.Fatalf("the sign-in ended with %v after %d attempts and showed %q, want the failure after one", err, attempts, s.refused)
	}
}
