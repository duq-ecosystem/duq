package agent

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
)

// written is an assistant message with the reasoning, when not empty, and the text, when not empty.
func written(reasoning, text string) dialog.Message {
	m := dialog.Message{Role: dialog.Assistant}
	if reasoning != "" {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Reasoning, Content: reasoning})
	}
	if text != "" {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Text, Content: text})
	}
	return m
}

func TestTheDraftOfAMessage(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		message dialog.Message
		want    channel.Draft
	}{
		{"no words yet is thinking", written("", ""), channel.Draft{}},
		{"reasoning without text is thinking", written("Plan", ""), channel.Draft{Thinking: "Plan"}},
		{"the thinking stays beside the text", written("Plan", "Hello"), channel.Draft{Text: "Hello", Thinking: "Plan"}},
		{"the thinking stays beside a leading marker line removed", written("Plan", "NO_REPLY\nHi"), channel.Draft{Text: "Hi", Thinking: "Plan"}},
		{"a beginning of the marker is held back", written("Plan", "NO_"), channel.Draft{Thinking: "Plan"}},
		{"the marker in any letter case with white space is held back", written("", " no_reply "), channel.Draft{}},
		{"a leading marker line is removed", written("", "NO_REPLY\nHi"), channel.Draft{Text: "Hi"}},
		{"a leading marker line alone is held back", written("", "NO_REPLY\n"), channel.Draft{}},
		{"text that only begins like the marker is shown", written("", "No, thanks"), channel.Draft{Text: "No, thanks"}},
		{"white space alone is held back", written("", " \n"), channel.Draft{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := draftOf(c.message); got != c.want {
				t.Fatalf("draftOf(%v) = %+v, want %+v", c.message, got, c.want)
			}
		})
	}
}

// shownDraft is one draft call: its address, id and draft.
type shownDraft struct {
	address string
	id      int64
	draft   channel.Draft
}

// drafts is a channel.Drafts that runs a function for every draft.
type drafts func(ctx context.Context, address string, id int64, d channel.Draft) error

func (f drafts) Draft(ctx context.Context, address string, id int64, d channel.Draft) error {
	return f(ctx, address, id, d)
}

// recorded returns drafts that record every call and return what answer returns for it, the number of calls before it
// given; and the record.
func recorded(answer func(n int) error) (drafts, *[]shownDraft) {
	var calls []shownDraft
	return func(_ context.Context, address string, id int64, d channel.Draft) error {
		calls = append(calls, shownDraft{address, id, d})
		return answer(len(calls) - 1)
	}, &calls
}

// none is the answer of a draft that was shown.
func none(int) error { return nil }

func TestTheFirstDraftIsTheThinking(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f, calls := recorded(none)
		d := startDrafter(t.Context(), func(error) {}, f, "42", 7)
		synctest.Wait()
		d.close()
		if want := []shownDraft{{"42", 7, channel.Draft{}}}; !reflect.DeepEqual(*calls, want) {
			t.Fatalf("the drafts are %v, want %v", *calls, want)
		}
	})
}

func TestOnlyTheLatestStateFollowsASlowDraft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		f, calls := recorded(func(n int) error {
			if n == 0 {
				<-release
			}
			return nil
		})
		d := startDrafter(t.Context(), func(error) {}, f, "42", 7)
		synctest.Wait()
		d.watch(written("", "One"))
		d.watch(written("", "One two"))
		d.watch(written("", "One two three"))
		close(release)
		synctest.Wait()
		d.close()
		want := []shownDraft{{"42", 7, channel.Draft{}}, {"42", 7, channel.Draft{Text: "One two three"}}}
		if !reflect.DeepEqual(*calls, want) {
			t.Fatalf("the drafts are %v, want %v", *calls, want)
		}
	})
}

func TestNoDraftAfterTheOutcome(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		f, calls := recorded(func(int) error {
			<-release
			return nil
		})
		d := startDrafter(t.Context(), func(error) {}, f, "42", 7)
		synctest.Wait()
		d.watch(written("", "Late"))
		closed := make(chan struct{})
		go func() {
			d.close()
			close(closed)
		}()
		synctest.Wait()
		close(release)
		<-closed
		if want := []shownDraft{{"42", 7, channel.Draft{}}}; !reflect.DeepEqual(*calls, want) {
			t.Fatalf("the drafts are %v, want %v", *calls, want)
		}
	})
}

func TestADraftTheLimitsHoldEndsNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f, calls := recorded(func(n int) error {
			if n == 0 {
				return channel.ErrDraftLater
			}
			return nil
		})
		var cause error
		d := startDrafter(t.Context(), func(err error) { cause = err }, f, "42", 7)
		synctest.Wait()
		d.watch(written("", "Hi"))
		synctest.Wait()
		d.close()
		want := []shownDraft{{"42", 7, channel.Draft{}}, {"42", 7, channel.Draft{Text: "Hi"}}}
		if !reflect.DeepEqual(*calls, want) || cause != nil {
			t.Fatalf("the drafts are %v and the cause %v, want %v and none", *calls, cause, want)
		}
	})
}

func TestAFailedDraftEndsTheCall(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		refused := errors.New("refused")
		f, calls := recorded(func(int) error { return refused })
		call, cancel := context.WithCancelCause(t.Context())
		d := startDrafter(call, cancel, f, "42", 7)
		synctest.Wait()
		d.watch(written("", "Hi"))
		synctest.Wait()
		d.close()
		if len(*calls) != 1 {
			t.Errorf("the drafts are %v, want the first one only", *calls)
		}
		err := failure(call, nil)
		if err == nil || err.Error() != "the live answer could not be shown: refused" {
			t.Fatalf("the failure of the call is %v, want the failed draft", err)
		}
	})
}

func TestARefusedDraftFailsTheTurn(t *testing.T) {
	t.Parallel()
	engineErr := errors.New("signal: killed")
	call, cancel := context.WithCancelCause(t.Context())
	if err := failure(call, engineErr); !errors.Is(err, engineErr) {
		t.Errorf("the failure of a call without a failed draft is %v, want %v", err, engineErr)
	}
	cancel(draftError{errors.New("E")})
	if err := failure(call, engineErr); err == nil || err.Error() != "the live answer could not be shown: E" {
		t.Fatalf("the failure of a call whose draft failed is %v, want the draft's", err)
	}
}
