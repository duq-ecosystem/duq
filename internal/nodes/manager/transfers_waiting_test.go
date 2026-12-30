package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/manager"
)

type connectivityHarness struct {
	mu     sync.Mutex
	online map[string]bool
	nest   bool
	nextID int
	subs   map[int]func(string)
}

func newConnectivityHarness(initial ...string) *connectivityHarness {
	h := &connectivityHarness{
		online: make(map[string]bool),
		subs:   make(map[int]func(string)),
	}
	for _, n := range initial {
		if n == "nest" {
			h.nest = true
		} else {
			h.online[n] = true
		}
	}
	return h
}

func (h *connectivityHarness) Connected() map[string]bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]bool, len(h.online))
	for k, v := range h.online {
		if v {
			out[k] = true
		}
	}
	return out
}

func (h *connectivityHarness) NestConnected() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.nest
}

func (h *connectivityHarness) OnConnect(fn func(string)) func() {
	h.mu.Lock()
	h.nextID++
	id := h.nextID
	h.subs[id] = fn
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		delete(h.subs, id)
		h.mu.Unlock()
	}
}

func (h *connectivityHarness) SetOffline(name string) {
	h.mu.Lock()
	if name == "nest" {
		h.nest = false
	} else {
		delete(h.online, name)
	}
	h.mu.Unlock()
}

func (h *connectivityHarness) SetOnline(name string) {
	h.mu.Lock()
	if name == "nest" {
		h.nest = true
	} else {
		h.online[name] = true
	}
	subs := make([]func(string), 0, len(h.subs))
	for _, fn := range h.subs {
		subs = append(subs, fn)
	}
	h.mu.Unlock()
	for _, fn := range subs {
		fn(name)
	}
}

func waitForTransferWaiting(t *testing.T, mgr *manager.Manager, id string) manager.TransferJob {
	t.Helper()
	for {
		jobs, err := mgr.TransferStatus(id)
		if err != nil {
			t.Fatalf("TransferStatus(%s) = %v", id, err)
		}
		if jobs[0].State == manager.TransferWaiting {
			return jobs[0]
		}
		if t.Context().Err() != nil {
			t.Fatalf("timeout waiting for transfer %s waiting state (last=%+v)", id, jobs[0])
		}
	}
}

type triggerProgressHandle struct {
	*spyProgressHandle
	onUpdate func(channel.Progress)
}

func (h *triggerProgressHandle) Update(ctx context.Context, p channel.Progress) error {
	err := h.spyProgressHandle.Update(ctx, p)
	if h.onUpdate != nil {
		h.onUpdate(p)
	}
	return err
}

// Pipeline: File and directory transfers pause in waiting on offline or disconnected endpoints and auto-resume on tunnel connect
func TestPipelineFileAndDirectoryTransfersPauseInWaitingAndAutoResumeOnTunnelConnect(t *testing.T) {
	t.Parallel()

	store := newMemTransferStore()
	conn := newConnectivityHarness("pc") // laptop and nest start offline; pc is online
	notified := make(chan string, 6)
	fileHandle := &spyProgressHandle{}
	var firstDirOnce sync.Once
	firstDirRecorded := make(chan struct{})
	dirHandle := &triggerProgressHandle{
		spyProgressHandle: &spyProgressHandle{},
		onUpdate: func(p channel.Progress) {
			if p.Current >= 200 {
				firstDirOnce.Do(func() { close(firstDirRecorded) })
			}
		},
	}

	var (
		mu       sync.Mutex
		attempts int
	)
	dropReady := make(chan struct{})
	dirDropReady := make(chan struct{})
	ft := &scriptTransfer{
		fn: func(ctx context.Context, srcPath, _ string, _ bool, _ string) (nodes.TransferResult, error) {
			if strings.HasSuffix(srcPath, "single.iso") {
				mu.Lock()
				attempts++
				cur := attempts
				mu.Unlock()
				if cur == 1 {
					// Stream 400/1000 bytes, then laptop goes to sleep mid-transfer!
					nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 400, TotalBytes: 1000, Via: "lan"})
					conn.SetOffline("laptop")
					close(dropReady)
					return nodes.TransferResult{}, nodes.ErrDisconnected
				}
				// Resumed attempt after laptop wakes up.
				nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 400, TotalBytes: 1000, Via: "relay"})
				nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 1000, TotalBytes: 1000, Via: "relay"})
				return nodes.TransferResult{BytesWritten: 1000, SHA256: "abcdef0123456789", Via: "relay"}, nil
			}
			// Directory files between phone and nest:
			if strings.HasSuffix(srcPath, "1.jpg") {
				return nodes.TransferResult{BytesWritten: 200, SHA256: "111", Via: "relay"}, nil
			}
			if strings.HasSuffix(srcPath, "2.jpg") {
				mu.Lock()
				attempts++
				cur := attempts
				mu.Unlock()
				if cur == 3 {
					select {
					case <-firstDirRecorded:
					case <-ctx.Done():
						return nodes.TransferResult{}, ctx.Err()
					}
					conn.SetOffline("nest")
					close(dirDropReady)
					return nodes.TransferResult{}, nodes.ErrNotConnected
				}
				return nodes.TransferResult{BytesWritten: 300, SHA256: "222", Via: "relay"}, nil
			}
			return nodes.TransferResult{}, errors.New("unexpected file " + srcPath)
		},
	}

	actions := &scriptActions{
		nodeFn: func(_ context.Context, node nodes.Name, path string, _ bool, _ int32) (nodes.ListDirResult, error) {
			switch node.String() {
			case "laptop":
				return nodes.ListDirResult{}, errors.New("not a directory")
			case "phone":
				if !conn.Connected()["phone"] {
					return nodes.ListDirResult{}, nodes.ErrNotConnected
				}
				return nodes.ListDirResult{
					RootPath: "/sdcard/DCIM",
					Entries: []nodes.DirEntry{
						{Path: "/sdcard/DCIM/1.jpg", Name: "1.jpg", Size: 200},
						{Path: "/sdcard/DCIM/2.jpg", Name: "2.jpg", Size: 300},
					},
				}, nil
			case "nest":
				if !conn.NestConnected() {
					return nodes.ListDirResult{}, nodes.ErrNotConnected
				}
				mu.Lock()
				cur := attempts
				mu.Unlock()
				if cur >= 3 && path == "/srv/photos" {
					// 1.jpg was already written before nest disconnected!
					return nodes.ListDirResult{
						RootPath: "/srv/photos",
						Entries:  []nodes.DirEntry{{Path: "/srv/photos/1.jpg", Name: "1.jpg", Size: 200}},
					}, nil
				}
				return nodes.ListDirResult{}, errors.New("destination does not exist")
			default:
				return nodes.ListDirResult{}, errors.New("destination does not exist")
			}
		},
	}

	var handlesMu sync.Mutex
	handles := []channel.ProgressHandle{fileHandle, dirHandle}
	mgr := manager.New(manager.Dependencies{
		Transfers:     store,
		Files:         ft,
		Actions:       actions,
		Connected:     conn.Connected,
		NestConnected: conn.NestConnected,
		OnConnect:     conn.OnConnect,
		WorkCtx:       t.Context(),
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) {
			handlesMu.Lock()
			defer handlesMu.Unlock()
			if len(handles) > 0 {
				h := handles[0]
				handles = handles[1:]
				return h, nil
			}
			h := &spyProgressHandle{}
			return h, nil
		},
		Notify: func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(mgr.Close)

	// 1. Start file transfer while laptop is offline -> starts in waiting without Fail or Notify.
	job, err := mgr.StartTransfer(t.Context(), "laptop", "/movies/single.iso", "pc", `D:\single.iso`, true)
	if err != nil {
		t.Fatalf("StartTransfer(offline source) = %v", err)
	}
	w1 := waitForTransferWaiting(t, mgr, job.ID)
	if w1.WaitingFor != "laptop" || store.state(job.ID) != manager.TransferWaiting {
		t.Fatalf("initial waiting job=%+v db=%q, want waiting for laptop", w1, store.state(job.ID))
	}
	statusOut, err := toolMap(t, mgr)["node_transfer_status"].Call(t.Context(), json.RawMessage(`{}`))
	if err != nil || statusOut.IsError || !strings.Contains(statusOut.Content, "[waiting]") || !strings.Contains(statusOut.Content, "waiting for laptop") {
		t.Fatalf("node_transfer_status while waiting = %+v, %v", statusOut, err)
	}
	select {
	case unexpected := <-notified:
		t.Fatalf("unexpected Notify while waiting: %q", unexpected)
	default:
	}

	// 2. Laptop connects -> starts streaming -> drops mid-transfer at 400 bytes -> re-enters waiting!
	conn.SetOnline("laptop")
	<-dropReady
	w2 := waitForTransferWaiting(t, mgr, job.ID)
	if w2.BytesTransferred != 400 || w2.WaitingFor != "laptop" || store.state(job.ID) != manager.TransferWaiting {
		t.Fatalf("mid-transfer waiting job=%+v db=%q", w2, store.state(job.ID))
	}
	fileHandle.mu.Lock()
	if fileHandle.failMsg != "" {
		t.Fatalf("ProgressHandle.Fail must NOT be called on disconnect: %q", fileHandle.failMsg)
	}
	sawWaitingUpdate := false
	for _, u := range fileHandle.updates {
		if strings.Contains(u.Detail, "waiting for laptop") {
			sawWaitingUpdate = true
		}
	}
	fileHandle.mu.Unlock()
	if !sawWaitingUpdate {
		t.Fatal("expected ProgressHandle update containing 'waiting for laptop'")
	}

	// 3. Laptop reconnects -> resumes reactively and completes!
	conn.SetOnline("laptop")
	note := waitNotice(t, notified)
	if !strings.Contains(note, "Transfer "+job.ID+" completed: 1000 bytes") {
		t.Fatalf("completion notice = %q", note)
	}
	if store.state(job.ID) != manager.TransferCompleted {
		t.Fatalf("persisted state = %q, want completed", store.state(job.ID))
	}
	fileHandle.mu.Lock()
	if fileHandle.failMsg != "" || !strings.Contains(fileHandle.doneMsg, "1000 bytes") {
		t.Fatalf("final fileHandle = (done=%q, fail=%q)", fileHandle.doneMsg, fileHandle.failMsg)
	}
	fileHandle.mu.Unlock()

	// 4. Directory transfer phone -> nest: starts with both offline, wakes when both connect, pauses mid-dir when nest drops, skips 1.jpg on resume, and completes!
	dirJob, err := mgr.StartTransferWithOptions(t.Context(), "phone", "/sdcard/DCIM", "nest", "/srv/photos", false, true)
	if err != nil {
		t.Fatalf("StartTransferWithOptions(phone -> nest) = %v", err)
	}
	dw1 := waitForTransferWaiting(t, mgr, dirJob.ID)
	if !strings.Contains(dw1.WaitingFor, "phone") || !strings.Contains(dw1.WaitingFor, "nest") {
		t.Fatalf("dir waitingFor = %q, want phone, nest", dw1.WaitingFor)
	}
	// Only phone connects -> narrows waitingFor to nest!
	conn.SetOnline("phone")
	for {
		st, sErr := mgr.TransferStatus(dirJob.ID)
		if sErr != nil {
			t.Fatal(sErr)
		}
		if st[0].State == manager.TransferWaiting && st[0].WaitingFor == "nest" {
			break
		}
		if t.Context().Err() != nil {
			t.Fatalf("timeout waiting for narrowed waitingFor=nest (last=%+v)", st[0])
		}
	}
	// Now nest connects -> transfers 1.jpg, drops on 2.jpg -> enters waiting for nest!
	conn.SetOnline("nest")
	<-dirDropReady
	dw2 := waitForTransferWaiting(t, mgr, dirJob.ID)
	if dw2.WaitingFor != "nest" || dw2.FilesDone != 1 {
		t.Fatalf("mid-dir waiting job = %+v, want waitingFor=nest filesDone=1", dw2)
	}
	// Nest reconnects -> skips already-written 1.jpg, finishes 2.jpg, notifies completion!
	conn.SetOnline("nest")
	dirNote := waitNotice(t, notified)
	if !strings.Contains(dirNote, "Transfer "+dirJob.ID+" completed: 2 files (500 bytes)") {
		t.Fatalf("dir completion notice = %q", dirNote)
	}

	// 5. Canceling a transfer while in waiting transitions to canceled, calls Fail and Notify, and persists canceled.
	conn.SetOffline("phone")
	waitCancelJob, err := mgr.StartTransfer(t.Context(), "phone", "/sdcard/a.mp4", "pc", `D:\a.mp4`, false)
	if err != nil {
		t.Fatal(err)
	}
	waitForTransferWaiting(t, mgr, waitCancelJob.ID)
	cancelOut, err := toolMap(t, mgr)["node_transfer_cancel"].Call(t.Context(), json.RawMessage(`{"transfer_id":"`+waitCancelJob.ID+`"}`))
	if err != nil || cancelOut.IsError {
		t.Fatalf("cancel waiting transfer = %+v, %v", cancelOut, err)
	}
	cancelNote := waitNotice(t, notified)
	if !strings.Contains(cancelNote, "Transfer "+waitCancelJob.ID+" canceled") {
		t.Fatalf("cancel waiting notice = %q", cancelNote)
	}
	if store.state(waitCancelJob.ID) != manager.TransferCanceled {
		t.Fatalf("canceled waiting persisted state = %q, want canceled", store.state(waitCancelJob.ID))
	}
}

func TestWaitingEndpointInferenceAndProgressErrorFallback(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		src, dst string
		err      error
		wantWait string
	}{
		{"laptop", "pc", fmt.Errorf("source node laptop: %w", nodes.ErrDisconnected), "laptop"},
		{"laptop", "pc", fmt.Errorf("write to pc: %w", io.ErrUnexpectedEOF), "pc"},
		{"laptop", "pc", io.EOF, "laptop, pc"},
		{"laptop", "laptop", io.EOF, "laptop"},
	} {
		conn := newConnectivityHarness("laptop", "pc")
		var once sync.Once
		mgr := manager.New(manager.Dependencies{
			Files: &scriptTransfer{
				fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
					var dropErr error
					once.Do(func() { dropErr = tc.err })
					if dropErr != nil {
						return nodes.TransferResult{}, dropErr
					}
					return nodes.TransferResult{BytesWritten: 10, SHA256: "abc", Via: "relay"}, nil
				},
			},
			Connected: conn.Connected,
			OnConnect: conn.OnConnect,
			WorkCtx:   t.Context(),
			StartProgress: func(context.Context, string) (channel.ProgressHandle, error) {
				return nil, errors.New("progress unavailable")
			},
		})
		job, err := mgr.StartTransferWithOptions(t.Context(), tc.src, "/a", tc.dst, "/b", true, false)
		if err != nil {
			t.Fatal(err)
		}
		w := waitForTransferWaiting(t, mgr, job.ID)
		if w.WaitingFor != tc.wantWait {
			t.Fatalf("WaitingFor(%s->%s, %v) = %q, want %q", tc.src, tc.dst, tc.err, w.WaitingFor, tc.wantWait)
		}
		conn.SetOnline(tc.src)
		for {
			st, sErr := mgr.TransferStatus(job.ID)
			if sErr != nil {
				t.Fatal(sErr)
			}
			if st[0].State == manager.TransferCompleted {
				if st[0].WaitingFor != "" {
					t.Fatalf("completed WaitingFor = %q, want empty", st[0].WaitingFor)
				}
				break
			}
			if t.Context().Err() != nil {
				t.Fatalf("timeout waiting for completion (last=%+v)", st[0])
			}
		}
		mgr.Close()
	}

	// Recursive transfer starting offline with failing StartProgress enters waiting cleanly without panicking.
	connOff := newConnectivityHarness()
	mgrDir := manager.New(manager.Dependencies{
		Files: &scriptTransfer{fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
			return nodes.TransferResult{}, nodes.ErrNotConnected
		}},
		Actions: &scriptActions{nodeFn: func(context.Context, nodes.Name, string, bool, int32) (nodes.ListDirResult, error) {
			return nodes.ListDirResult{}, nodes.ErrNotConnected
		}},
		Connected: connOff.Connected,
		OnConnect: connOff.OnConnect,
		WorkCtx:   t.Context(),
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) {
			return nil, errors.New("progress unavailable")
		},
	})
	defer mgrDir.Close()
	dJob, err := mgrDir.StartTransferWithOptions(t.Context(), "laptop", "/dir", "pc", "/dst", false, true)
	if err != nil {
		t.Fatal(err)
	}
	dw := waitForTransferWaiting(t, mgrDir, dJob.ID)
	if dw.WaitingFor != "laptop, pc" {
		t.Fatalf("WaitingFor = %q, want laptop, pc", dw.WaitingFor)
	}
}
