package manager_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/manager"
)

type memTransferStore struct {
	mu      sync.Mutex
	records map[string]nodes.TransferRecord
	order   []string
	saveErr error
	listErr error
}

func newMemTransferStore() *memTransferStore {
	return &memTransferStore{records: make(map[string]nodes.TransferRecord)}
}

func (s *memTransferStore) SaveTransfer(_ context.Context, r nodes.TransferRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return s.saveErr
	}
	if _, ok := s.records[r.ID]; !ok {
		s.order = append(s.order, r.ID)
	}
	s.records[r.ID] = r
	return nil
}

func (s *memTransferStore) UpdateTransferState(_ context.Context, id, state string, updatedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[id]
	if !ok {
		return nil
	}
	r.State = state
	r.UpdatedAt = updatedAt
	s.records[id] = r
	return nil
}

func (s *memTransferStore) ListRunningTransfers(_ context.Context) ([]nodes.TransferRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}
	var out []nodes.TransferRecord
	for _, id := range s.order {
		if r := s.records[id]; r.State == manager.TransferRunning {
			out = append(out, r)
		}
	}
	return slices.Clone(out), nil
}

func (s *memTransferStore) state(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.records[id].State
}

// Pipeline: Running transfers persist across shutdown and auto-resume on restart
func TestPipelineRunningTransfersPersistAcrossShutdownAndAutoResumeOnRestart(t *testing.T) {
	t.Parallel()

	store := newMemTransferStore()
	shutCtx, shutCancel := context.WithCancel(t.Context())
	started1 := make(chan struct{})
	notified1 := make(chan string, 1)

	mgr1 := manager.New(manager.Dependencies{
		Transfers: store,
		Files: &fakeTransfer{fn: func(ctx context.Context) (nodes.TransferResult, error) {
			close(started1)
			<-ctx.Done()
			return nodes.TransferResult{}, ctx.Err()
		}},
		WorkCtx: shutCtx,
		Notify:  func(_ context.Context, text string) { notified1 <- text },
	})

	job, err := mgr1.StartTransfer(t.Context(), "laptop", "/big.iso", "pc", `C:\big.iso`, true)
	if err != nil {
		t.Fatalf("StartTransfer() = %v", err)
	}
	if st := store.state(job.ID); st != manager.TransferRunning {
		t.Fatalf("persisted state after start = %q, want running", st)
	}
	<-started1
	shutCancel()
	mgr1.Close()

	// Graceful shutdown must leave persisted state running and emit no notification.
	if st := store.state(job.ID); st != manager.TransferRunning {
		t.Fatalf("persisted state after shutdown = %q, want running", st)
	}
	select {
	case unexpected := <-notified1:
		t.Fatalf("unexpected notify on shutdown: %q", unexpected)
	default:
	}

	// Restarting a new Manager resumes the persisted transfer under its original ID without duplicating.
	started2 := make(chan struct{})
	release2 := make(chan struct{})
	notified2 := make(chan string, 2)
	mgr2 := manager.New(manager.Dependencies{
		Transfers: store,
		Files: &fakeTransfer{fn: func(context.Context) (nodes.TransferResult, error) {
			close(started2)
			<-release2
			return nodes.TransferResult{BytesWritten: 512, SHA256: "deadbeef", Via: "lan"}, nil
		}},
		WorkCtx: t.Context(),
		Notify:  func(_ context.Context, text string) { notified2 <- text },
	})
	t.Cleanup(mgr2.Close)

	if err := mgr2.ResumePending(t.Context()); err != nil {
		t.Fatalf("ResumePending() = %v", err)
	}
	<-started2
	if err := mgr2.ResumePending(t.Context()); err != nil {
		t.Fatalf("second ResumePending() = %v", err)
	}
	close(release2)
	msg := waitNotice(t, notified2)
	if !strings.Contains(msg, "Transfer "+job.ID+" completed:") {
		t.Fatalf("resumed notice = %q, want original id %s", msg, job.ID)
	}
	if st := store.state(job.ID); st != manager.TransferCompleted {
		t.Fatalf("persisted state after completion = %q, want completed", st)
	}

	// Explicit cancel persists canceled state.
	cancelStarted := make(chan struct{})
	cancelMgr := manager.New(manager.Dependencies{
		Transfers: store,
		Files: &fakeTransfer{fn: func(ctx context.Context) (nodes.TransferResult, error) {
			close(cancelStarted)
			<-ctx.Done()
			return nodes.TransferResult{}, ctx.Err()
		}},
		WorkCtx: t.Context(),
		Notify:  func(_ context.Context, text string) { notified2 <- text },
	})
	t.Cleanup(cancelMgr.Close)
	cj, err := cancelMgr.StartTransfer(t.Context(), "laptop", "/c", "pc", "/c", false)
	if err != nil {
		t.Fatal(err)
	}
	<-cancelStarted
	if _, err := cancelMgr.CancelTransfer(cj.ID); err != nil {
		t.Fatal(err)
	}
	waitNotice(t, notified2)
	if st := store.state(cj.ID); st != manager.TransferCanceled {
		t.Fatalf("persisted state after cancel = %q, want canceled", st)
	}

	// Failed transfer persists failed state.
	failMgr := manager.New(manager.Dependencies{
		Transfers: store,
		Files:     &fakeTransfer{err: errors.New("disk full")},
		WorkCtx:   t.Context(),
		Notify:    func(_ context.Context, text string) { notified2 <- text },
	})
	t.Cleanup(failMgr.Close)
	fj, err := failMgr.StartTransfer(t.Context(), "laptop", "/f", "pc", "/f", false)
	if err != nil {
		t.Fatal(err)
	}
	waitNotice(t, notified2)
	if st := store.state(fj.ID); st != manager.TransferFailed {
		t.Fatalf("persisted state after failure = %q, want failed", st)
	}

	// SaveTransfer error aborts StartTransfer without launching.
	errStore := newMemTransferStore()
	errStore.saveErr = errors.New("db down")
	errMgr := manager.New(manager.Dependencies{
		Transfers: errStore,
		Files: &fakeTransfer{fn: func(context.Context) (nodes.TransferResult, error) {
			t.Fatal("failed SaveTransfer must not start transfer")
			return nodes.TransferResult{}, nil
		}},
		WorkCtx: t.Context(),
	})
	t.Cleanup(errMgr.Close)
	if _, err := errMgr.StartTransfer(t.Context(), "laptop", "/x", "pc", "/y", false); err == nil {
		t.Fatal("expected SaveTransfer error")
	}

	// ResumePending guards: missing Files, recursive without Actions.
	noFiles := manager.New(manager.Dependencies{Transfers: store, WorkCtx: t.Context()})
	t.Cleanup(noFiles.Close)
	if err := noFiles.ResumePending(t.Context()); err == nil {
		t.Fatal("expected error when Files is nil")
	}
	srcName, err := nodes.ParseName("laptop")
	if err != nil {
		t.Fatal(err)
	}
	dstName, err := nodes.ParseName("pc")
	if err != nil {
		t.Fatal(err)
	}
	recStore := newMemTransferStore()
	if err := recStore.SaveTransfer(t.Context(), nodes.TransferRecord{
		ID: "tr-rec", SourceNode: srcName, SourcePath: "/dir", DestNode: dstName, DestPath: "/dst",
		Recursive: true, State: manager.TransferRunning,
	}); err != nil {
		t.Fatal(err)
	}
	noActions := manager.New(manager.Dependencies{
		Transfers: recStore,
		Files:     &fakeTransfer{},
		WorkCtx:   t.Context(),
	})
	t.Cleanup(noActions.Close)
	if err := noActions.ResumePending(t.Context()); err != nil {
		t.Fatalf("ResumePending(recursive no actions) = %v", err)
	}
	if st := recStore.state("tr-rec"); st != manager.TransferFailed {
		t.Fatalf("recursive-without-actions persisted state = %q, want failed", st)
	}
}
