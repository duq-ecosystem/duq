package agent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

func TestPipelineAFailedEngineAwaitedAppendLogsAndContinues(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		j := &failingJournal{Journal: p.Journal}
		p.Journal = j
		p.EngineDown = "engine down notice"
		logged := logs(&p)
		p.Engine = enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			j.failing.Store(true)
			req.Waiting()
			j.failing.Store(false)
			return engine.Reply{Message: assistant("ok")}, nil
		})

		serve(t, p, ch, message("one", "one"))

		if got := logged(); !strings.Contains(got, `"msg":"engine awaited event not appended"`) {
			t.Errorf("log = %s; want engine awaited event not appended", got)
		}
	})
}

func TestPipelineMultipleWaitingCallsInOneTurnSendEngineDownOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.EngineDown = "engine down notice"
		p.Engine = enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			req.Waiting()
			req.Waiting()
			return engine.Reply{Message: assistant("ok")}, nil
		})

		serve(t, p, ch, message("one", "one"))

		if got, want := ch.Calls(), []string{"send 4242: engine down notice", "send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("channel calls = %q; want %q", got, want)
		}
		if got, want := data(t, p.Journal, engineAwaited), []string{"{}"}; !slices.Equal(got, want) {
			t.Errorf("engine.awaited = %q; want %q", got, want)
		}
	})
}

func TestPipelineAFailedEngineDownSendRecordsItsErrorAndContinuesTheTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		failing := &failingPart{cards: ch, text: "engine down notice", part: 0, err: errors.New("send E")}
		p := parts(t, failing)
		p.EngineDown = "engine down notice"
		p.Engine = enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			req.Waiting()
			return engine.Reply{Message: assistant("ok")}, nil
		})

		serve(t, p, ch, message("one", "one"))

		if got, want := ch.Calls(), []string{"send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("channel calls = %q; want %q", got, want)
		}
		if got, want := data(t, p.Journal, engineAwaited), []string{`{"error":"send E"}`}; !slices.Equal(got, want) {
			t.Errorf("engine.awaited = %q; want %q", got, want)
		}
	})
}

func TestPipelineAJournalWithEngineAwaitedIsReadCleanlyOnStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		seq := add(t, p.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("one")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, mustEvent(t, seq, engineAwaited, awaitedData{}))
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("ok")}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
		add(t, p.Journal, mustEvent(t, seq, answerDelivered, noData{}))

		serve(t, p, ch)
	})
}

func TestPipelineWaitingDuringCancelledContextAppendsNoAwaited(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, stalledSend{ch})
		p.EngineDown = "engine down notice"
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			req.Waiting()
			return engine.Reply{}, ctx.Err()
		})
		stop := running(t, p)
		say(t, ch, message("one", "one"))
		if err := stop(); err != nil {
			t.Fatalf("Run() = %v", err)
		}
		if got := data(t, p.Journal, engineAwaited); len(got) != 0 {
			t.Errorf("engine.awaited = %q; want none when stopped", got)
		}
	})
}
