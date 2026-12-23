package provision_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/provision"
)

// shown is a screen of a sign-in that records, in order, what it is asked to show and what the sign-in does.
type shown struct {
	engineadapter.Dialogue
	did []string
}

func (s *shown) Steps(steps []string) error {
	s.did = append(s.did, "steps: "+steps[0])
	return nil
}

// adapterOn returns an adapter whose runtime's own sign-in ends with runtime and whose question ends with login, each
// recorded on s.
func adapterOn(s *shown, runtime, login error) engineadapter.Adapter {
	return engineadapter.Adapter{
		RuntimeSignInSteps: []string{"Open the link."},
		RuntimeSignIn: func(context.Context, engineadapter.Config, engineadapter.Terminal) error {
			s.did = append(s.did, "runtime")
			return runtime
		},
		Login: func(_ context.Context, _ engineadapter.Config, d engineadapter.Dialogue) error {
			if d != engineadapter.Dialogue(s) {
				return errors.New("the question is asked in another dialogue than the screen")
			}
			s.did = append(s.did, "login")
			return login
		},
	}
}

// Pipeline: The steps are shown before the runtime's sign-in, and Duq's question follows it
func TestTheStepsAreShownBeforeTheRuntimesSignInAndDuqsQuestionFollowsIt(t *testing.T) {
	t.Parallel()
	s := &shown{}
	err := provision.SignIn(t.Context(), s, adapterOn(s, nil, nil), engineadapter.Config{}, engineadapter.Terminal{})
	if want := []string{"steps: Open the link.", "runtime", "login"}; err != nil || !slices.Equal(s.did, want) {
		t.Errorf("SignIn() = %v after %q; want nil after %q", err, s.did, want)
	}
}

func TestARuntimesSignInThatFailsEndsTheSignInBeforeDuqsQuestion(t *testing.T) {
	t.Parallel()
	s := &shown{}
	failed := errors.New("the runtime ended with the status 1")
	err := provision.SignIn(t.Context(), s, adapterOn(s, failed, nil), engineadapter.Config{}, engineadapter.Terminal{})
	if want := []string{"steps: Open the link.", "runtime"}; !errors.Is(err, failed) || !slices.Equal(s.did, want) {
		t.Errorf("SignIn() = %v after %q; want %v after %q", err, s.did, failed, want)
	}
}

func TestAnEngineWithoutARuntimesSignInIsAskedDuqsQuestionAlone(t *testing.T) {
	t.Parallel()
	s := &shown{}
	refused := errors.New("the provider is not reachable")
	adapter := adapterOn(s, nil, refused)
	adapter.RuntimeSignIn, adapter.RuntimeSignInSteps = nil, nil
	err := provision.SignIn(t.Context(), s, adapter, engineadapter.Config{}, engineadapter.Terminal{})
	if want := []string{"login"}; !errors.Is(err, refused) || !slices.Equal(s.did, want) {
		t.Errorf("SignIn() = %v after %q; want %v after %q", err, s.did, refused, want)
	}
}
