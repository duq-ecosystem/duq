package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/manager"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type spyProgressHandle struct {
	mu      sync.Mutex
	updates []channel.Progress
	doneMsg string
	failMsg string
	doneErr error
	failErr error
}

func (s *spyProgressHandle) Update(_ context.Context, p channel.Progress) error {
	s.mu.Lock()
	s.updates = append(s.updates, p)
	s.mu.Unlock()
	return nil
}

func (s *spyProgressHandle) Done(ctx context.Context, summary string) error {
	s.mu.Lock()
	s.doneErr = ctx.Err()
	s.doneMsg = summary
	s.mu.Unlock()
	return nil
}

func (s *spyProgressHandle) Fail(ctx context.Context, reason string) error {
	s.mu.Lock()
	s.failErr = ctx.Err()
	s.failMsg = reason
	s.mu.Unlock()
	return nil
}

func toolMap(t *testing.T, mgr *manager.Manager) map[string]tools.Tool {
	t.Helper()
	list, err := mgr.Tools()
	if err != nil {
		t.Fatalf("Tools() error = %v", err)
	}
	out := make(map[string]tools.Tool, len(list))
	for _, tl := range list {
		out[tl.Name] = tl
	}
	return out
}

func extractTransferID(t *testing.T, content string) string {
	t.Helper()
	const prefix = "started transfer "
	_, rest, ok := strings.Cut(content, prefix)
	if !ok {
		t.Fatalf("missing %q in %q", prefix, content)
	}
	id, _, ok := strings.Cut(rest, ":")
	if !ok || !strings.HasPrefix(id, "tr-") {
		t.Fatalf("invalid transfer id in %q", content)
	}
	return id
}

// Pipeline: node_transfer returns immediately runs in background updates progress and notifies completion
func TestPipelineNodeTransferReturnsImmediatelyUpdatesProgressAndNotifies(t *testing.T) {
	t.Parallel()

	var (
		clockMu sync.Mutex
		now     = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	)
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	started := make(chan struct{})
	release := make(chan struct{})
	notified := make(chan string, 2)
	handle := &spyProgressHandle{}
	var gotTitle string

	ft := &fakeTransfer{
		fn: func(ctx context.Context) (nodes.TransferResult, error) {
			close(started)
			<-release
			// First sample sets resumed baseline (no spike).
			nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 100, TotalBytes: 0, Via: "relay"})
			advance(2 * time.Second)
			nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 500, TotalBytes: 1000, Via: "relay"})
			advance(12 * time.Second)
			nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 700, TotalBytes: 1000, Via: "relay"})
			return nodes.TransferResult{BytesWritten: 1000, SHA256: "0123456789abcdef0123"}, nil
		},
	}

	mgr := manager.New(manager.Dependencies{
		Files:   ft,
		WorkCtx: t.Context(),
		Now: func() time.Time {
			clockMu.Lock()
			defer clockMu.Unlock()
			return now
		},
		StartProgress: func(_ context.Context, title string) (channel.ProgressHandle, error) {
			gotTitle = title
			return handle, nil
		},
		Notify: func(_ context.Context, text string) {
			notified <- text
		},
	})
	t.Cleanup(mgr.Close)

	tl := toolMap(t, mgr)["node_transfer"]
	stepCtx, cancelStep := context.WithCancel(t.Context())
	res, err := tl.Call(stepCtx, json.RawMessage(`{"source_node":"laptop","source_path":"/dir/a.iso","dest_node":"nas","dest_path":"/dst/a.iso"}`))
	cancelStep() // Ending the model step must not cancel the background transfer.
	if err != nil || res.IsError {
		t.Fatalf("node_transfer Call() = %+v, %v", res, err)
	}
	id := extractTransferID(t, res.Content)

	<-started
	close(release)

	var note string
	select {
	case note = <-notified:
	case <-t.Context().Done():
		t.Fatal("timeout waiting for completion notice")
	}

	if gotTitle != "📦 laptop → nas: a.iso" {
		t.Fatalf("progress title = %q", gotTitle)
	}
	wantSubstrs := []string{"Transfer " + id + " completed:", "1000 bytes", "laptop:/dir/a.iso -> nas:/dst/a.iso", "sha256=0123456789abcdef0123", "via=relay"}
	for _, want := range wantSubstrs {
		if !strings.Contains(note, want) {
			t.Fatalf("notice %q missing %q", note, want)
		}
	}

	handle.mu.Lock()
	defer handle.mu.Unlock()
	if len(handle.updates) != 3 {
		t.Fatalf("updates = %d, want 3", len(handle.updates))
	}
	if handle.updates[0].RateBytesPerSec != 0 || handle.updates[0].ETA != 0 {
		t.Fatalf("first resumed baseline update = %+v, want zero rate/ETA", handle.updates[0])
	}
	if handle.updates[1].RateBytesPerSec != 200 || handle.updates[1].ETA != 2500*time.Millisecond || handle.updates[1].Detail != "via relay" {
		t.Fatalf("second update = %+v, want rate=200 ETA=2.5s via relay", handle.updates[1])
	}
	if !strings.Contains(handle.doneMsg, "1000 bytes") || !strings.Contains(handle.doneMsg, "0123456789ab") {
		t.Fatalf("doneMsg = %q", handle.doneMsg)
	}
	if handle.updates[0].Total != 0 || handle.updates[1].Total != 1000 {
		t.Fatalf("totals = (%d, %d), want (0, 1000)", handle.updates[0].Total, handle.updates[1].Total)
	}
	if st, err := mgr.TransferStatus(id); err != nil || st[0].TotalBytes != 1000 || st[0].BytesTransferred != 1000 {
		t.Fatalf("final status = %+v, %v", st, err)
	}

	// StartProgress error must not prevent the transfer from completing and notifying.
	var noProgTitle string
	mgrNoProg := manager.New(manager.Dependencies{
		Files:   &fakeTransfer{res: nodes.TransferResult{BytesWritten: 42, SHA256: "short"}},
		WorkCtx: t.Context(),
		StartProgress: func(_ context.Context, title string) (channel.ProgressHandle, error) {
			noProgTitle = title
			return nil, errors.New("telegram down")
		},
		Notify: func(_ context.Context, text string) {
			notified <- text
		},
	})
	t.Cleanup(mgrNoProg.Close)
	if _, err := mgrNoProg.StartTransfer(t.Context(), "pc", `C:\tmp\clip.mp4`, "nas", "/clip.mp4", false); err != nil {
		t.Fatalf("StartTransfer(progress err) = %v", err)
	}
	select {
	case msg := <-notified:
		if !strings.Contains(msg, "42 bytes") || !strings.Contains(msg, "via=relay") {
			t.Fatalf("notice(no progress) = %q", msg)
		}
	case <-t.Context().Done():
		t.Fatal("timeout waiting for no-progress notice")
	}
	if noProgTitle != "📦 pc → nas: clip.mp4" {
		t.Fatalf("noProgTitle = %q", noProgTitle)
	}
}

// Pipeline: node_transfer failure and cancel update progress handle and notify outcome
func TestPipelineNodeTransferFailureAndCancelUpdateProgressAndNotify(t *testing.T) {
	t.Parallel()

	notified := make(chan string, 4)
	failHandle := &spyProgressHandle{}
	failMgr := manager.New(manager.Dependencies{
		Files:         &fakeTransfer{err: errors.New("disk full")},
		WorkCtx:       t.Context(),
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) { return failHandle, nil },
		Notify:        func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(failMgr.Close)

	failJob, err := failMgr.StartTransfer(t.Context(), "laptop", "/a", "nas", "/b", false)
	if err != nil {
		t.Fatalf("StartTransfer(fail) = %v", err)
	}
	select {
	case note := <-notified:
		if !strings.Contains(note, "failed") || !strings.Contains(note, "disk full") {
			t.Fatalf("fail notice = %q", note)
		}
	case <-t.Context().Done():
		t.Fatal("timeout waiting for fail notice")
	}
	failHandle.mu.Lock()
	if failHandle.failMsg != "disk full" {
		t.Fatalf("failHandle.failMsg = %q", failHandle.failMsg)
	}
	failHandle.mu.Unlock()
	if st, err := failMgr.TransferStatus(failJob.ID); err != nil || st[0].State != manager.TransferFailed {
		t.Fatalf("fail status = %+v, %v", st, err)
	}

	// Explicit cancel notifies and calls Fail with non-canceled core context.
	cancelStarted := make(chan struct{})
	cancelHandle := &spyProgressHandle{}
	cancelMgr := manager.New(manager.Dependencies{
		Files: &fakeTransfer{fn: func(ctx context.Context) (nodes.TransferResult, error) {
			close(cancelStarted)
			<-ctx.Done()
			return nodes.TransferResult{}, ctx.Err()
		}},
		WorkCtx:       t.Context(),
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) { return cancelHandle, nil },
		Notify:        func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(cancelMgr.Close)

	cJob, err := cancelMgr.StartTransfer(t.Context(), "laptop", "/big", "nas", "/big", false)
	if err != nil {
		t.Fatalf("StartTransfer(cancel) = %v", err)
	}
	<-cancelStarted
	if _, err := cancelMgr.CancelTransfer(cJob.ID); err != nil {
		t.Fatalf("CancelTransfer() = %v", err)
	}
	select {
	case note := <-notified:
		if !strings.Contains(note, "canceled") {
			t.Fatalf("cancel notice = %q", note)
		}
	case <-t.Context().Done():
		t.Fatal("timeout waiting for cancel notice")
	}
	cancelHandle.mu.Lock()
	if cancelHandle.failMsg != "canceled" || cancelHandle.failErr != nil {
		t.Fatalf("cancelHandle = %+v, want failMsg=canceled and live context", cancelHandle)
	}
	cancelHandle.mu.Unlock()
	if st, err := cancelMgr.TransferStatus(cJob.ID); err != nil || st[0].State != manager.TransferCanceled {
		t.Fatalf("cancel status = %+v, %v", st, err)
	}

	// Core shutdown cancels in-flight transfers without calling Notify or ProgressHandle.Fail.
	shutCtx, shutCancel := context.WithCancel(t.Context())
	shutStarted := make(chan struct{})
	shutHandle := &spyProgressHandle{}
	shutNotified := make(chan string, 1)
	shutMgr := manager.New(manager.Dependencies{
		Files: &fakeTransfer{fn: func(ctx context.Context) (nodes.TransferResult, error) {
			close(shutStarted)
			<-ctx.Done()
			return nodes.TransferResult{}, ctx.Err()
		}},
		WorkCtx:       shutCtx,
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) { return shutHandle, nil },
		Notify:        func(_ context.Context, text string) { shutNotified <- text },
	})
	shutJob, err := shutMgr.StartTransfer(t.Context(), "laptop", "/s", "nas", "/s", false)
	if err != nil {
		t.Fatalf("StartTransfer(shutdown) = %v", err)
	}
	<-shutStarted
	shutCancel()
	shutMgr.Close()
	if st, err := shutMgr.TransferStatus(shutJob.ID); err != nil || st[0].State != manager.TransferCanceled {
		t.Fatalf("shutdown status = %+v, %v", st, err)
	}
	select {
	case unexpected := <-shutNotified:
		t.Fatalf("unexpected notify during shutdown: %q", unexpected)
	default:
	}
	shutHandle.mu.Lock()
	if shutHandle.failMsg != "" {
		t.Fatalf("unexpected Fail during shutdown: %q", shutHandle.failMsg)
	}
	shutHandle.mu.Unlock()
}

// Pipeline: node_transfer_status lists active and recent transfers with progress metrics
func TestPipelineNodeTransferStatusListsActiveAndRecentTransfers(t *testing.T) {
	t.Parallel()

	block := make(chan struct{})
	activeStarted := make(chan struct{})
	done := make(chan struct{}, 60)

	ft := &fakeTransfer{
		fn: func(ctx context.Context) (nodes.TransferResult, error) {
			select {
			case <-ctx.Done():
				return nodes.TransferResult{}, ctx.Err()
			default:
			}
			nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 25, TotalBytes: 100, Via: "relay"})
			<-block
			return nodes.TransferResult{BytesWritten: 100, SHA256: "deadbeef"}, nil
		},
	}

	mgr := manager.New(manager.Dependencies{
		Files:   ft,
		WorkCtx: t.Context(),
		Notify:  func(context.Context, string) { done <- struct{}{} },
	})
	t.Cleanup(mgr.Close)

	byName := toolMap(t, mgr)
	statusTool := byName["node_transfer_status"]
	if statusTool.Consequences || statusTool.Card != nil {
		t.Fatal("node_transfer_status must not require approval")
	}

	// Empty state.
	emptyRes, err := statusTool.Call(t.Context(), json.RawMessage(`{}`))
	if err != nil || emptyRes.IsError || emptyRes.Content != "no transfers" {
		t.Fatalf("empty status = %+v, %v", emptyRes, err)
	}

	// Start 50 finished transfers: none should be pruned yet.
	close(block)
	var firstID, secondID, thirdID string
	for i := range 52 {
		j, err := mgr.StartTransfer(t.Context(), "laptop", fmt.Sprintf("/f%d", i), "nas", fmt.Sprintf("/d%d", i), false)
		if err != nil {
			t.Fatalf("StartTransfer(%d) = %v", i, err)
		}
		switch i {
		case 0:
			firstID = j.ID
		case 1:
			secondID = j.ID
		case 2:
			thirdID = j.ID
		}
		<-done
		if i == 49 {
			if _, err := mgr.TransferStatus(firstID); err != nil {
				t.Fatalf("50th transfer should keep firstID %s: %v", firstID, err)
			}
		}
	}

	// Start one active transfer.
	block = make(chan struct{})
	ft.fn = func(ctx context.Context) (nodes.TransferResult, error) {
		nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 50, TotalBytes: 200, Via: "relay"})
		close(activeStarted)
		<-block
		return nodes.TransferResult{BytesWritten: 200, SHA256: "cafe"}, nil
	}
	activeJob, err := mgr.StartTransfer(t.Context(), "laptop", "/active.bin", "nas", "/active.bin", false)
	if err != nil {
		t.Fatalf("StartTransfer(active) = %v", err)
	}
	<-activeStarted

	listRes, err := statusTool.Call(t.Context(), json.RawMessage(`{}`))
	if err != nil || listRes.IsError {
		t.Fatalf("list status = %+v, %v", listRes, err)
	}
	lines := strings.Split(listRes.Content, "\n")
	if len(lines) != 51 {
		t.Fatalf("len(lines) = %d, want 51 (1 active + 50 recent)", len(lines))
	}
	if !strings.Contains(lines[0], activeJob.ID) || !strings.Contains(lines[0], "[running]") || !strings.Contains(lines[0], "25% (50/200 bytes, via=relay)") {
		t.Fatalf("active line = %q", lines[0])
	}
	if !strings.Contains(lines[1], "[completed]") || !strings.Contains(lines[1], "sha256=deadbeef") {
		t.Fatalf("latest finished line = %q", lines[1])
	}
	if _, err := mgr.TransferStatus(firstID); err == nil {
		t.Fatalf("oldest finished transfer %s should have been pruned", firstID)
	}
	if _, err := mgr.TransferStatus(secondID); err == nil {
		t.Fatalf("second oldest finished transfer %s should have been pruned", secondID)
	}
	if _, err := mgr.TransferStatus(thirdID); err != nil {
		t.Fatalf("third finished transfer %s should still be retained: %v", thirdID, err)
	}

	singleRes, err := statusTool.Call(t.Context(), json.RawMessage(fmt.Sprintf(`{"transfer_id":%q}`, activeJob.ID)))
	if err != nil || singleRes.IsError || !strings.Contains(singleRes.Content, activeJob.ID) {
		t.Fatalf("single status = %+v, %v", singleRes, err)
	}
	if res, err := statusTool.Call(t.Context(), json.RawMessage(`{"transfer_id":"tr-missing"}`)); err != nil || !res.IsError {
		t.Fatalf("unknown status = %+v, %v", res, err)
	}
	if res, err := statusTool.Call(t.Context(), json.RawMessage(`{"transfer_id":123}`)); err != nil || !res.IsError {
		t.Fatalf("bad schema status = %+v, %v", res, err)
	}
	close(block)
	<-done
}

// Pipeline: node_transfer_cancel stops an active transfer and rejects finished or unknown IDs
func TestPipelineNodeTransferCancelStopsActiveAndRejectsFinishedOrUnknown(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	notified := make(chan string, 2)
	ft := &fakeTransfer{
		fn: func(ctx context.Context) (nodes.TransferResult, error) {
			close(started)
			<-ctx.Done()
			return nodes.TransferResult{}, ctx.Err()
		},
	}
	mgr := manager.New(manager.Dependencies{
		Files:   ft,
		WorkCtx: t.Context(),
		Notify:  func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(mgr.Close)

	byName := toolMap(t, mgr)
	cancelTool := byName["node_transfer_cancel"]
	if cancelTool.Consequences || cancelTool.Card != nil {
		t.Fatal("node_transfer_cancel must not require approval")
	}

	activeJob, err := mgr.StartTransfer(t.Context(), "laptop", "/huge.bin", "nas", "/huge.bin", false)
	if err != nil {
		t.Fatalf("StartTransfer(active) = %v", err)
	}
	<-started

	res, err := cancelTool.Call(t.Context(), json.RawMessage(fmt.Sprintf(`{"transfer_id":%q}`, activeJob.ID)))
	if err != nil || res.IsError || !strings.Contains(res.Content, "canceled transfer "+activeJob.ID) {
		t.Fatalf("cancel active = %+v, %v", res, err)
	}
	<-notified

	// Canceling an already finished transfer, empty ID, unknown ID, or invalid schema returns error result.
	for _, raw := range []string{
		fmt.Sprintf(`{"transfer_id":%q}`, activeJob.ID),
		`{"transfer_id":""}`,
		`{"transfer_id":"tr-nope"}`,
		`{"transfer_id":42}`,
	} {
		out, err := cancelTool.Call(t.Context(), json.RawMessage(raw))
		if err != nil || !out.IsError {
			t.Fatalf("cancel(%s) = %+v, %v, want error result", raw, out, err)
		}
	}
}
