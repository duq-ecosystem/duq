package remote

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func TestCheapPoolExecutesVoiceAndUITaskConcurrentlyWithoutBlocking(t *testing.T) {
	t.Parallel()

	inUITool := make(chan struct{})
	releaseUITool := make(chan struct{})

	stepFn := func(workerID string) enginetest.Step {
		return func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if req.System == "ui_task" {
				res, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"action":"click"}`))
				if err != nil {
					return engine.Reply{}, err
				}
				return engine.Reply{
					Message: dialog.TextMessage(dialog.Assistant, "ui:"+res.Content),
					Session: workerID,
				}, nil
			}
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, "talker:ok"),
				Session: workerID,
			}, nil
		}
	}

	lis := serve(t, NewLevelPoolsServer(map[models.Level][]engine.Engine{
		models.Default: {enginetest.New(enginetest.Answer("default"))},
		models.Cheap:   {enginetest.New(stepFn("cheap-1")), enginetest.New(stepFn("cheap-2"))},
	}))

	uiTools := toolstest.New()
	uiTools.Add(tools.Tool{Name: "browser_act"}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
		close(inUITool)
		select {
		case <-releaseUITool:
			return tools.Result{Content: "clicked"}, nil
		case <-ctx.Done():
			return tools.Result{}, ctx.Err()
		}
	})

	uiClient := NewLevelClient(connect(t, lis), models.Cheap, 30*time.Second)
	voiceClient := NewLevelClient(connect(t, lis), models.Cheap, 30*time.Second)

	type stepOutcome struct {
		reply engine.Reply
		err   error
	}
	uiDone := make(chan stepOutcome, 1)
	go func() {
		reply, err := uiClient.Step(t.Context(), engine.Request{
			System: "ui_task",
			Tools:  uiTools,
		})
		uiDone <- stepOutcome{reply: reply, err: err}
	}()

	<-inUITool

	voiceCtx, cancelVoice := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelVoice()
	voiceReply, err := voiceClient.Step(voiceCtx, engine.Request{System: "talker"})
	if err != nil || voiceReply.Message.Text() != "talker:ok" {
		t.Fatalf("talker Step = (%+v, %v); want talker:ok, nil", voiceReply, err)
	}
	if voiceReply.Session != "cheap-2" {
		t.Errorf("talker Step ran on slot %q; want %q while cheap-1 served ui_task", voiceReply.Session, "cheap-2")
	}

	select {
	case out := <-uiDone:
		t.Fatalf("ui_task finished before releaseUITool closed: %+v", out)
	default:
	}

	close(releaseUITool)
	uiOut := <-uiDone
	if uiOut.err != nil || uiOut.reply.Message.Text() != "ui:clicked" || uiOut.reply.Session != "cheap-1" {
		t.Fatalf("ui_task Step = (%+v, %v); want ui:clicked on cheap-1, nil", uiOut.reply, uiOut.err)
	}
}

func TestLevelPoolRoutesBySystemPromptAffinityWithoutCrossContamination(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	seen := map[string][]string{}
	recordWorker := func(id string, onEnter func(system string)) *enginetest.Engine {
		return enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			mu.Lock()
			seen[id] = append(seen[id], req.System)
			mu.Unlock()
			if onEnter != nil {
				onEnter(req.System)
			}
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, id+":"+req.System),
				Session: id,
			}, nil
		})
	}

	var barrierMu sync.Mutex
	var barrier func(system string)
	hook := func(system string) {
		barrierMu.Lock()
		fn := barrier
		barrierMu.Unlock()
		if fn != nil {
			fn(system)
		}
	}

	lis := serve(t, NewLevelPoolsServer(map[models.Level][]engine.Engine{
		models.Cheap: {recordWorker("w0", hook), recordWorker("w1", hook)},
	}))
	c := NewLevelClient(connect(t, lis), models.Cheap, 30*time.Second)

	// Interleaved sequential calls from cold start must warm w0 for "talker" and w1 for "ui_task", then stick to each.
	for _, sys := range []string{"talker", "ui_task", "talker", "talker", "ui_task", "talker", "ui_task", "ui_task"} {
		reply, err := c.Step(t.Context(), engine.Request{System: sys})
		if err != nil {
			t.Fatalf("Step(%q) = %v; want nil", sys, err)
		}
		wantWorker := "w0"
		if sys == "ui_task" {
			wantWorker = "w1"
		}
		if reply.Session != wantWorker {
			t.Fatalf("Step(%q) routed to %q; want %q", sys, reply.Session, wantWorker)
		}
	}

	// Concurrent rounds must also keep strict prompt affinity on each warm worker.
	for range 4 {
		bothIn := make(chan struct{})
		var entered int
		barrierMu.Lock()
		barrier = func(string) {
			barrierMu.Lock()
			entered++
			if entered == 2 {
				close(bothIn)
			}
			barrierMu.Unlock()
			<-bothIn
		}
		barrierMu.Unlock()

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			reply, err := c.Step(t.Context(), engine.Request{System: "talker"})
			if err != nil || reply.Session != "w0" {
				t.Errorf("concurrent Step(talker) = (%+v, %v); want session w0, nil", reply, err)
			}
		}()
		go func() {
			defer wg.Done()
			reply, err := c.Step(t.Context(), engine.Request{System: "ui_task"})
			if err != nil || reply.Session != "w1" {
				t.Errorf("concurrent Step(ui_task) = (%+v, %v); want session w1, nil", reply, err)
			}
		}()
		wg.Wait()
	}

	mu.Lock()
	w0Seen := slices.Clone(seen["w0"])
	w1Seen := slices.Clone(seen["w1"])
	mu.Unlock()

	for _, s := range w0Seen {
		if s != "talker" {
			t.Errorf("w0 saw system prompt %q; want only %q (got %v)", s, "talker", w0Seen)
		}
	}
	for _, s := range w1Seen {
		if s != "ui_task" {
			t.Errorf("w1 saw system prompt %q; want only %q (got %v)", s, "ui_task", w1Seen)
		}
	}

	// Tier-3 fallback: when all warm workers have different prompts, an idle worker still serves a new prompt.
	barrierMu.Lock()
	barrier = nil
	barrierMu.Unlock()
	otherReply, err := c.Step(t.Context(), engine.Request{System: "summarizer"})
	if err != nil || otherReply.Session != "w0" {
		t.Fatalf("Step(summarizer) = (%+v, %v); want fallback to idle w0, nil", otherReply, err)
	}
	uiReply, err := c.Step(t.Context(), engine.Request{System: "ui_task"})
	if err != nil || uiReply.Session != "w1" {
		t.Fatalf("Step(ui_task) after fallback = (%+v, %v); want preserved warm w1, nil", uiReply, err)
	}
}

func TestLevelPoolQueuesThirdCallerAndHonorsContextCancellation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		entered0, release0 := make(chan struct{}), make(chan struct{})
		entered1, release1 := make(chan struct{}), make(chan struct{})
		var mu sync.Mutex
		var calls []string

		worker := func(id string, firstEntered, firstRelease chan struct{}) *enginetest.Engine {
			first := true
			return enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
				mu.Lock()
				calls = append(calls, id+":"+req.System)
				isFirst := first
				first = false
				mu.Unlock()
				if isFirst {
					close(firstEntered)
					select {
					case <-firstRelease:
					case <-ctx.Done():
						return engine.Reply{}, ctx.Err()
					}
				}
				return engine.Reply{
					Message: dialog.TextMessage(dialog.Assistant, id+":"+req.System),
					Session: id,
				}, nil
			})
		}

		lis := serve(t, NewLevelPoolsServer(map[models.Level][]engine.Engine{
			models.Cheap:  {worker("w0", entered0, release0), worker("w1", entered1, release1)},
			models.Strong: nil,
		}))
		c := NewLevelClient(connect(t, lis), models.Cheap, 30*time.Second)

		// Empty pool level is omitted and rejected with InvalidArgument.
		_, emptyErr := NewLevelClient(connect(t, lis), models.Strong, 30*time.Second).Step(t.Context(), engine.Request{})
		if status.Code(emptyErr) != codes.InvalidArgument {
			t.Fatalf("Step on empty level pool = %v; want InvalidArgument", emptyErr)
		}

		done0 := make(chan error, 1)
		go func() {
			_, err := c.Step(t.Context(), engine.Request{System: "talker"})
			done0 <- err
		}()
		<-entered0

		done1 := make(chan error, 1)
		go func() {
			_, err := c.Step(t.Context(), engine.Request{System: "ui_task"})
			done1 <- err
		}()
		<-entered1

		// 3rd caller cancels while queued behind busy workers.
		cancelCtx, cancel := context.WithCancel(t.Context())
		cancelledDone := make(chan error, 1)
		go func() {
			_, err := c.Step(cancelCtx, engine.Request{System: "cancelled-waiter"})
			cancelledDone <- err
		}()

		// 4th caller stays queued and must acquire w1 as soon as w1 finishes.
		type queuedOutcome struct {
			reply engine.Reply
			err   error
		}
		queuedDone := make(chan queuedOutcome, 1)
		go func() {
			reply, err := c.Step(t.Context(), engine.Request{System: "queued-ui"})
			queuedDone <- queuedOutcome{reply: reply, err: err}
		}()

		synctest.Wait()
		mu.Lock()
		duringBusy := len(calls)
		mu.Unlock()
		if duringBusy != 2 {
			t.Fatalf("calls started while both workers busy = %d; want 2", duringBusy)
		}

		cancel()
		if err := <-cancelledDone; !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled queued Step = %v; want %v", err, context.Canceled)
		}

		close(release1)
		if err := <-done1; err != nil {
			t.Fatalf("worker 1 Step = %v; want nil", err)
		}
		qOut := <-queuedDone
		if qOut.err != nil || qOut.reply.Session != "w1" {
			t.Fatalf("queued Step after w1 release = (%+v, %v); want session w1, nil", qOut.reply, qOut.err)
		}

		close(release0)
		if err := <-done0; err != nil {
			t.Fatalf("worker 0 Step = %v; want nil", err)
		}
	})
}
