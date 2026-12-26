package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/manager"
)

type recordedCall struct {
	srcPath   string
	dstPath   string
	overwrite bool
	reqID     string
}

type scriptActions struct {
	mu      sync.Mutex
	calls   []string
	listFn  func(ctx context.Context, path string, recursive bool, maxEntries int32) (nodes.ListDirResult, error)
	nodeFn  func(ctx context.Context, node nodes.Name, path string, recursive bool, maxEntries int32) (nodes.ListDirResult, error)
	execErr error
}

func (s *scriptActions) ListDir(ctx context.Context, node nodes.Name, path string, recursive bool, maxEntries int32, _ string) (nodes.ListDirResult, error) {
	s.mu.Lock()
	s.calls = append(s.calls, path)
	nodeFn := s.nodeFn
	fn := s.listFn
	s.mu.Unlock()
	if nodeFn != nil {
		return nodeFn(ctx, node, path, recursive, maxEntries)
	}
	if fn != nil {
		return fn(ctx, path, recursive, maxEntries)
	}
	return nodes.ListDirResult{}, errors.New("not configured")
}

func (s *scriptActions) ExecCommand(context.Context, nodes.Name, string, string, int32, string) (nodes.ExecResult, error) {
	return nodes.ExecResult{}, s.execErr
}

type scriptTransfer struct {
	mu    sync.Mutex
	calls []recordedCall
	fn    func(ctx context.Context, srcPath, dstPath string, overwrite bool, reqID string) (nodes.TransferResult, error)
}

func (s *scriptTransfer) Transfer(ctx context.Context, _ nodes.Name, srcPath string, _ nodes.Name, dstPath string, overwrite bool, reqID string) (nodes.TransferResult, error) {
	s.mu.Lock()
	s.calls = append(s.calls, recordedCall{srcPath: srcPath, dstPath: dstPath, overwrite: overwrite, reqID: reqID})
	fn := s.fn
	s.mu.Unlock()
	return fn(ctx, srcPath, dstPath, overwrite, reqID)
}

func waitNotice(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case msg := <-ch:
		return msg
	case <-t.Context().Done():
		t.Fatal("timeout waiting for notification")
		return ""
	}
}

// Pipeline: Directory transfer copies nested files cross-platform with aggregated progress and notifies completion
func TestPipelineDirectoryTransferCrossPlatformAggregatedProgress(t *testing.T) {
	t.Parallel()

	var (
		clockMu sync.Mutex
		now     = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	)
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	handle := &spyProgressHandle{}
	notified := make(chan string, 4)
	var gotTitle string

	actions := &scriptActions{
		nodeFn: func(_ context.Context, node nodes.Name, _ string, recursive bool, maxEntries int32) (nodes.ListDirResult, error) {
			if node.String() == "pc" {
				return nodes.ListDirResult{}, errors.New("destination does not exist")
			}
			if !recursive {
				t.Fatal("expected initial recursive ListDir")
			}
			if maxEntries != 50000 {
				t.Fatalf("maxEntries = %d, want 50000", maxEntries)
			}
			return nodes.ListDirResult{
				RootPath: "/home/danny/Sims 4/Mods",
				Entries: []nodes.DirEntry{
					{Path: "/home/danny/Sims 4/Mods/CAS", Name: "CAS", IsDir: true},
					{Path: "/home/danny/Sims 4/Mods/CAS/hair.package", Name: "hair.package", Size: 400},
					{Path: "/home/danny/Sims 4/Mods/mc.ts4script", Name: "mc.ts4script", Size: 600},
				},
			}, nil
		},
	}

	firstDone := make(chan struct{})
	activeStarted := make(chan struct{})
	releaseSecond := make(chan struct{})
	ft := &scriptTransfer{
		fn: func(ctx context.Context, srcPath, _ string, _ bool, _ string) (nodes.TransferResult, error) {
			if strings.HasSuffix(srcPath, "hair.package") {
				nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 100, TotalBytes: 400, Via: "lan"})
				advance(time.Second)
				nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 400, TotalBytes: 400, Via: "lan"})
				defer close(firstDone)
				return nodes.TransferResult{BytesWritten: 400, SHA256: "aaa", Via: "lan"}, nil
			}
			<-firstDone
			// Simulate resuming from partial 200 bytes on second file over relay.
			advance(time.Second)
			nodes.ReportTransferProgress(ctx, nodes.TransferProgress{BytesTransferred: 200, TotalBytes: 600, Via: "relay"})
			close(activeStarted)
			<-releaseSecond
			advance(time.Second)
			return nodes.TransferResult{BytesWritten: 600, SHA256: "bbb", Via: "relay"}, nil
		},
	}

	mgr := manager.New(manager.Dependencies{
		Files:   ft,
		Actions: actions,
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
		Notify: func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(mgr.Close)

	tl := toolMap(t, mgr)["node_transfer"]
	raw := json.RawMessage(`{"source_node":"laptop","source_path":"/home/danny/Sims 4/Mods","dest_node":"pc","dest_path":"C:\\Users\\danny\\Mods","overwrite":true}`)
	res, err := tl.Call(t.Context(), raw)
	if err != nil || res.IsError {
		t.Fatalf("node_transfer Call() = %+v, %v", res, err)
	}
	id := extractTransferID(t, res.Content)

	<-activeStarted
	statusOut, err := toolMap(t, mgr)["node_transfer_status"].Call(t.Context(), json.RawMessage(`{"transfer_id":"`+id+`"}`))
	if err != nil || statusOut.IsError {
		t.Fatalf("node_transfer_status = %+v, %v", statusOut, err)
	}
	if !strings.Contains(statusOut.Content, "1/2 files") || !strings.Contains(statusOut.Content, "file=mc.ts4script") {
		t.Fatalf("active status = %q, want 1/2 files and current file", statusOut.Content)
	}
	close(releaseSecond)

	note := waitNotice(t, notified)
	for _, want := range []string{"Transfer " + id + " completed:", "2 files (1000 bytes)", "via=lan+relay"} {
		if !strings.Contains(note, want) {
			t.Fatalf("completion notice %q missing %q", note, want)
		}
	}
	if gotTitle != "📁 laptop → pc: Mods (2 files)" {
		t.Fatalf("progress title = %q", gotTitle)
	}

	ft.mu.Lock()
	if len(ft.calls) != 2 {
		t.Fatalf("transfer calls = %d, want 2", len(ft.calls))
	}
	bySrc := make(map[string]recordedCall, len(ft.calls))
	for _, c := range ft.calls {
		bySrc[c.srcPath] = c
	}
	if c := bySrc["/home/danny/Sims 4/Mods/CAS/hair.package"]; c.dstPath != `C:\Users\danny\Mods\CAS\hair.package` || !c.overwrite {
		t.Fatalf("hair call = %+v", c)
	}
	if c := bySrc["/home/danny/Sims 4/Mods/mc.ts4script"]; c.dstPath != `C:\Users\danny\Mods\mc.ts4script` || c.reqID != "transfer:"+id+":2" {
		t.Fatalf("mc call = %+v", c)
	}
	ft.mu.Unlock()

	handle.mu.Lock()
	if !strings.Contains(handle.doneMsg, "2 files, 1000 bytes (via=lan+relay)") {
		t.Fatalf("doneMsg = %q", handle.doneMsg)
	}
	sawDetail := false
	for _, u := range handle.updates {
		if strings.Contains(u.Detail, "file 2/2 · mc.ts4script") {
			sawDetail = true
		}
	}
	handle.mu.Unlock()
	if !sawDetail {
		t.Fatal("missing file 2/2 detail update")
	}

	// Verify reverse direction (Windows -> Linux) and StartProgress failure tolerance.
	winActions := &scriptActions{
		nodeFn: func(_ context.Context, node nodes.Name, _ string, _ bool, _ int32) (nodes.ListDirResult, error) {
			if node.String() == "laptop" {
				return nodes.ListDirResult{}, errors.New("destination does not exist")
			}
			return nodes.ListDirResult{
				RootPath: `C:\Mods`,
				Entries: []nodes.DirEntry{
					{Path: `C:\Mods\sub\a.package`, Name: "a.package", Size: 50},
				},
			}, nil
		},
	}
	winFT := &scriptTransfer{
		fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
			return nodes.TransferResult{BytesWritten: 50, Via: "lan"}, nil
		},
	}
	winMgr := manager.New(manager.Dependencies{
		Files:         winFT,
		Actions:       winActions,
		WorkCtx:       t.Context(),
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) { return nil, errors.New("tg down") },
		Notify:        func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(winMgr.Close)
	if _, err := winMgr.StartTransferWithOptions(t.Context(), "pc", `C:\Mods`, "laptop", "/home/danny/Mods", false, true); err != nil {
		t.Fatalf("StartTransferWithOptions(win->linux) = %v", err)
	}
	winNote := waitNotice(t, notified)
	if !strings.Contains(winNote, "1 files (50 bytes)") || !strings.Contains(winNote, "via=lan") {
		t.Fatalf("win->linux notice = %q", winNote)
	}
	winFT.mu.Lock()
	if winFT.calls[0].dstPath != "/home/danny/Mods/sub/a.package" {
		t.Fatalf("win->linux dstPath = %q", winFT.calls[0].dstPath)
	}
	winFT.mu.Unlock()
}

// Pipeline: Directory transfer handles empty directories, BFS pagination, and flat directory limit
func TestPipelineDirectoryTransferEmptyBFSAndFlatLimit(t *testing.T) {
	t.Parallel()

	notified := make(chan string, 6)
	emptyHandle := &spyProgressHandle{}
	emptyMgr := manager.New(manager.Dependencies{
		Files: &scriptTransfer{fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
			t.Fatal("empty directory must not call Files.Transfer")
			return nodes.TransferResult{}, nil
		}},
		Actions: &scriptActions{
			listFn: func(context.Context, string, bool, int32) (nodes.ListDirResult, error) {
				return nodes.ListDirResult{
					RootPath: "/empty",
					Entries:  []nodes.DirEntry{{Path: "/empty/sub", Name: "sub", IsDir: true}},
				}, nil
			},
		},
		WorkCtx:       t.Context(),
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) { return emptyHandle, nil },
		Notify:        func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(emptyMgr.Close)
	if _, err := emptyMgr.StartTransfer(t.Context(), "laptop", "/empty", "pc", `C:\Empty`, false); err != nil {
		t.Fatal(err)
	}
	if msg := waitNotice(t, notified); !strings.Contains(msg, "0 files (0 bytes)") {
		t.Fatalf("empty notice = %q", msg)
	}
	emptyHandle.mu.Lock()
	if emptyHandle.doneMsg != "0 files (0 bytes)" {
		t.Fatalf("empty doneMsg = %q", emptyHandle.doneMsg)
	}
	emptyHandle.mu.Unlock()

	// BFS pagination when recursive ListDir returns Truncated=true.
	bfsFT := &scriptTransfer{
		fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
			return nodes.TransferResult{BytesWritten: 10, Via: "relay"}, nil
		},
	}
	bfsMgr := manager.New(manager.Dependencies{
		Files: bfsFT,
		Actions: &scriptActions{
			nodeFn: func(_ context.Context, node nodes.Name, path string, recursive bool, _ int32) (nodes.ListDirResult, error) {
				if node.String() != "laptop" {
					return nodes.ListDirResult{}, errors.New("destination does not exist")
				}
				if recursive {
					return nodes.ListDirResult{RootPath: "/big", Truncated: true}, nil
				}
				switch path {
				case "/big":
					return nodes.ListDirResult{
						RootPath: "/big",
						Entries: []nodes.DirEntry{
							{Path: "/big/sub1", Name: "sub1", IsDir: true},
							{Path: "/big/sub2", Name: "sub2", IsDir: true},
							{Path: "/big/root.txt", Name: "root.txt", Size: 10},
						},
					}, nil
				case "/big/sub1":
					return nodes.ListDirResult{
						RootPath: "/big/sub1",
						Entries:  []nodes.DirEntry{{Path: "/big/sub1/a.txt", Name: "a.txt", Size: 10}},
					}, nil
				default:
					return nodes.ListDirResult{
						RootPath: "/big/sub2",
						Entries:  []nodes.DirEntry{{Path: "/big/sub2/b.txt", Name: "b.txt", Size: 10}},
					}, nil
				}
			},
		},
		WorkCtx: t.Context(),
		Notify:  func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(bfsMgr.Close)
	if _, err := bfsMgr.StartTransfer(t.Context(), "laptop", "/big", "nas", "/dst", false); err != nil {
		t.Fatal(err)
	}
	if msg := waitNotice(t, notified); !strings.Contains(msg, "3 files (30 bytes)") {
		t.Fatalf("bfs notice = %q", msg)
	}
	bfsFT.mu.Lock()
	if len(bfsFT.calls) != 3 {
		t.Fatalf("bfs calls = %+v, want 3", bfsFT.calls)
	}
	bfsDsts := map[string]bool{}
	for _, c := range bfsFT.calls {
		bfsDsts[c.dstPath] = true
	}
	if !bfsDsts["/dst/root.txt"] || !bfsDsts["/dst/sub1/a.txt"] || !bfsDsts["/dst/sub2/b.txt"] {
		t.Fatalf("bfs dsts = %+v", bfsDsts)
	}
	bfsFT.mu.Unlock()

	// Oversized single flat directory fails explicitly without falling back to single-file transfer.
	flatMgr := manager.New(manager.Dependencies{
		Files: &scriptTransfer{fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
			t.Fatal("flat-limit error must not fall back to single-file transfer")
			return nodes.TransferResult{}, nil
		}},
		Actions: &scriptActions{
			listFn: func(context.Context, string, bool, int32) (nodes.ListDirResult, error) {
				return nodes.ListDirResult{RootPath: "/huge", Truncated: true}, nil
			},
		},
		WorkCtx: t.Context(),
		Notify:  func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(flatMgr.Close)
	if _, err := flatMgr.StartTransfer(t.Context(), "laptop", "/huge", "nas", "/dst", false); err != nil {
		t.Fatal(err)
	}
	if msg := waitNotice(t, notified); !strings.Contains(msg, "failed") || !strings.Contains(msg, "50000") {
		t.Fatalf("flat-limit notice = %q", msg)
	}
}

// Pipeline: Directory transfer falls back to single file or fails explicitly when recursive is set
func TestPipelineDirectoryTransferFallbackAndRecursiveErrors(t *testing.T) {
	t.Parallel()

	notified := make(chan string, 4)

	// Non-recursive call on a regular file falls back cleanly to single-file transfer.
	fallbackFT := &scriptTransfer{
		fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
			return nodes.TransferResult{BytesWritten: 77, SHA256: "abc", Via: "lan"}, nil
		},
	}
	mgr := manager.New(manager.Dependencies{
		Files: fallbackFT,
		Actions: &scriptActions{
			listFn: func(context.Context, string, bool, int32) (nodes.ListDirResult, error) {
				return nodes.ListDirResult{}, errors.New(`"/a.txt" is not a directory`)
			},
		},
		WorkCtx: t.Context(),
		Notify:  func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(mgr.Close)

	if _, err := mgr.StartTransfer(t.Context(), "laptop", "/a.txt", "nas", "/b.txt", false); err != nil {
		t.Fatalf("StartTransfer(file) = %v", err)
	}
	if msg := waitNotice(t, notified); !strings.Contains(msg, "77 bytes") || !strings.Contains(msg, "via=lan") {
		t.Fatalf("fallback notice = %q", msg)
	}

	// Recursive call on a regular file fails explicitly without calling Files.Transfer.
	recMgr := manager.New(manager.Dependencies{
		Files: &scriptTransfer{fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
			t.Fatal("recursive=true must not fall back to single-file transfer")
			return nodes.TransferResult{}, nil
		}},
		Actions: &scriptActions{
			listFn: func(context.Context, string, bool, int32) (nodes.ListDirResult, error) {
				return nodes.ListDirResult{}, errors.New(`"/a.txt" is not a directory`)
			},
		},
		WorkCtx: t.Context(),
		Notify:  func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(recMgr.Close)
	if _, err := recMgr.StartTransferWithOptions(t.Context(), "laptop", "/a.txt", "nas", "/b.txt", false, true); err != nil {
		t.Fatalf("StartTransferWithOptions(recursive on file) = %v", err)
	}
	if msg := waitNotice(t, notified); !strings.Contains(msg, "failed") || !strings.Contains(msg, "not a directory") {
		t.Fatalf("recursive error notice = %q", msg)
	}

	// Invalid relative entry fails explicitly even when recursive=false.
	badEntryMgr := manager.New(manager.Dependencies{
		Files: &scriptTransfer{fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
			t.Fatal("invalid directory entry must not fall back to single-file transfer")
			return nodes.TransferResult{}, nil
		}},
		Actions: &scriptActions{
			listFn: func(context.Context, string, bool, int32) (nodes.ListDirResult, error) {
				return nodes.ListDirResult{
					RootPath: "/dir",
					Entries:  []nodes.DirEntry{{Path: "/dir/../escape.txt", Name: "escape.txt", Size: 1}},
				}, nil
			},
		},
		WorkCtx: t.Context(),
		Notify:  func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(badEntryMgr.Close)
	if _, err := badEntryMgr.StartTransfer(t.Context(), "laptop", "/dir", "nas", "/dst", false); err != nil {
		t.Fatal(err)
	}
	if msg := waitNotice(t, notified); !strings.Contains(msg, "failed") || !strings.Contains(msg, "unsafe segment") {
		t.Fatalf("invalid entry notice = %q", msg)
	}

	// Recursive call with nil Actions fails synchronously.
	noActions := manager.New(manager.Dependencies{Files: fallbackFT, WorkCtx: t.Context()})
	t.Cleanup(noActions.Close)
	if _, err := noActions.StartTransferWithOptions(t.Context(), "laptop", "/dir", "nas", "/dst", false, true); err == nil {
		t.Fatal("expected synchronous error when recursive=true and Actions is nil")
	}
}

// Pipeline: Directory transfer skips matching destination files and transfers remaining files concurrently
func TestPipelineDirectoryTransferSkipsMatchingFilesAndRunsConcurrently(t *testing.T) {
	t.Parallel()

	srcEntries := make([]nodes.DirEntry, 0, 12)
	srcEntries = append(srcEntries,
		nodes.DirEntry{Path: "/src/skip1.bin", Name: "skip1.bin", Size: 100},
		nodes.DirEntry{Path: "/src/skip2.bin", Name: "skip2.bin", Size: 200},
		nodes.DirEntry{Path: "/src/zero.bin", Name: "zero.bin", Size: 0},
		nodes.DirEntry{Path: "/src/mismatch.bin", Name: "mismatch.bin", Size: 300},
	)
	for _, name := range []string{"f1.bin", "f2.bin", "f3.bin", "f4.bin", "f5.bin", "f6.bin", "f7.bin", "f8.bin"} {
		srcEntries = append(srcEntries, nodes.DirEntry{Path: "/src/" + name, Name: name, Size: 50})
	}
	var srcAttempts atomic.Int32
	actions := &scriptActions{
		nodeFn: func(_ context.Context, node nodes.Name, _ string, _ bool, maxEntries int32) (nodes.ListDirResult, error) {
			if maxEntries != 50000 {
				t.Fatalf("maxEntries = %d, want 50000", maxEntries)
			}
			if node.String() == "laptop" {
				if srcAttempts.Add(1) == 1 {
					return nodes.ListDirResult{}, nodes.ErrNotConnected
				}
				return nodes.ListDirResult{RootPath: "/src", Entries: srcEntries}, nil
			}
			return nodes.ListDirResult{
				RootPath: `C:\Dst`,
				Entries: []nodes.DirEntry{
					{Path: `C:\Dst\sub`, Name: "sub", IsDir: true},
					{Path: `C:\Dst\..\escape.bin`, Name: "escape.bin", Size: 1},
					{Path: `C:\Dst\skip1.bin`, Name: "skip1.bin", Size: 100},
					{Path: `C:\Dst\skip2.bin`, Name: "skip2.bin", Size: 200},
					{Path: `C:\Dst\zero.bin`, Name: "zero.bin", Size: 0},
					{Path: `C:\Dst\mismatch.bin`, Name: "mismatch.bin", Size: 150},
				},
			}, nil
		},
	}

	var inFlight, maxInFlight atomic.Int32
	sixReady := make(chan struct{})
	var sixOnce sync.Once
	ft := &scriptTransfer{
		fn: func(ctx context.Context, srcPath, _ string, _ bool, _ string) (nodes.TransferResult, error) {
			if strings.Contains(srcPath, "skip") {
				t.Errorf("already-matching file %s must be skipped", srcPath)
			}
			cur := inFlight.Add(1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			if cur == 6 {
				sixOnce.Do(func() { close(sixReady) })
			}
			if cur <= 6 && !strings.HasSuffix(srcPath, "f7.bin") && !strings.HasSuffix(srcPath, "f8.bin") {
				select {
				case <-sixReady:
				case <-ctx.Done():
				}
			}
			inFlight.Add(-1)
			size := int64(50)
			switch {
			case strings.HasSuffix(srcPath, "zero.bin"):
				size = 0
			case strings.HasSuffix(srcPath, "mismatch.bin"):
				size = 300
			}
			return nodes.TransferResult{BytesWritten: size, Via: "lan"}, nil
		},
	}

	handle := &spyProgressHandle{}
	notified := make(chan string, 2)
	mgr := manager.New(manager.Dependencies{
		Files:         ft,
		Actions:       actions,
		WorkCtx:       t.Context(),
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) { return handle, nil },
		Notify:        func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(mgr.Close)

	if _, err := mgr.StartTransfer(t.Context(), "laptop", "/src", "pc", `C:\Dst`, true); err != nil {
		t.Fatal(err)
	}
	note := waitNotice(t, notified)
	if !strings.Contains(note, "12 files (1000 bytes)") || !strings.Contains(note, "via=lan") {
		t.Fatalf("notice = %q, want 12 files (1000 bytes) via=lan", note)
	}
	if srcAttempts.Load() != 2 {
		t.Fatalf("srcAttempts = %d, want 2 (1 retry after ErrNotConnected)", srcAttempts.Load())
	}
	if got := maxInFlight.Load(); got != 6 {
		t.Fatalf("maxInFlight = %d, want 6", got)
	}
	ft.mu.Lock()
	if len(ft.calls) != 10 {
		t.Fatalf("transfer calls = %d, want 10 (2 skipped)", len(ft.calls))
	}
	ft.mu.Unlock()
	handle.mu.Lock()
	if len(handle.updates) == 0 || handle.updates[0].Current != 300 || !strings.Contains(handle.updates[0].Detail, "file 2/12") {
		t.Fatalf("first update = %+v, want skipped bytes 300 and file 2/12", handle.updates)
	}
	handle.mu.Unlock()

	// All files already present on dst finishes immediately with zero Transfer calls.
	allSkipActions := &scriptActions{
		nodeFn: func(context.Context, nodes.Name, string, bool, int32) (nodes.ListDirResult, error) {
			return nodes.ListDirResult{
				RootPath: "/all",
				Entries:  []nodes.DirEntry{{Path: "/all/done.bin", Name: "done.bin", Size: 42}},
			}, nil
		},
	}
	allSkipMgr := manager.New(manager.Dependencies{
		Files: &scriptTransfer{fn: func(context.Context, string, string, bool, string) (nodes.TransferResult, error) {
			t.Fatal("all-skipped transfer must not call Files.Transfer")
			return nodes.TransferResult{}, nil
		}},
		Actions: allSkipActions,
		WorkCtx: t.Context(),
		Notify:  func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(allSkipMgr.Close)
	if _, err := allSkipMgr.StartTransfer(t.Context(), "laptop", "/all", "pc", "/dst", false); err != nil {
		t.Fatal(err)
	}
	if msg := waitNotice(t, notified); !strings.Contains(msg, "1 files (42 bytes)") {
		t.Fatalf("all-skip notice = %q", msg)
	}
}

// Pipeline: Directory transfer stops on cancel and reports file-level failure
func TestPipelineDirectoryTransferCancelShutdownAndFileFailure(t *testing.T) {
	t.Parallel()

	twoFiles := &scriptActions{
		nodeFn: func(_ context.Context, node nodes.Name, _ string, _ bool, _ int32) (nodes.ListDirResult, error) {
			if node.String() != "laptop" {
				return nodes.ListDirResult{}, errors.New("destination does not exist")
			}
			return nodes.ListDirResult{
				RootPath: "/dir",
				Entries: []nodes.DirEntry{
					{Path: "/dir/1.bin", Name: "1.bin", Size: 10},
					{Path: "/dir/2.bin", Name: "2.bin", Size: 20},
				},
			}, nil
		},
	}
	eightFiles := &scriptActions{
		nodeFn: func(_ context.Context, node nodes.Name, _ string, _ bool, _ int32) (nodes.ListDirResult, error) {
			if node.String() != "laptop" {
				return nodes.ListDirResult{}, errors.New("destination does not exist")
			}
			entries := make([]nodes.DirEntry, 0, 8)
			for _, name := range []string{"1.bin", "2.bin", "3.bin", "4.bin", "5.bin", "6.bin", "7.bin", "8.bin"} {
				entries = append(entries, nodes.DirEntry{Path: "/dir/" + name, Name: name, Size: 10})
			}
			return nodes.ListDirResult{RootPath: "/dir", Entries: entries}, nil
		},
	}

	// Explicit cancel mid-directory stops further files beyond active workers, calls Fail, and notifies.
	notified := make(chan string, 4)
	var startedCount atomic.Int32
	sixActive := make(chan struct{})
	var sixOnce sync.Once
	cancelHandle := &spyProgressHandle{}
	cancelFT := &scriptTransfer{
		fn: func(ctx context.Context, srcPath, _ string, _ bool, _ string) (nodes.TransferResult, error) {
			if strings.HasSuffix(srcPath, "7.bin") || strings.HasSuffix(srcPath, "8.bin") {
				t.Errorf("canceled directory transfer must not start queued file %s", srcPath)
			}
			if startedCount.Add(1) == 6 {
				sixOnce.Do(func() { close(sixActive) })
			}
			<-ctx.Done()
			return nodes.TransferResult{}, ctx.Err()
		},
	}
	cancelMgr := manager.New(manager.Dependencies{
		Files:         cancelFT,
		Actions:       eightFiles,
		WorkCtx:       t.Context(),
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) { return cancelHandle, nil },
		Notify:        func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(cancelMgr.Close)
	cJob, err := cancelMgr.StartTransfer(t.Context(), "laptop", "/dir", "nas", "/dst", false)
	if err != nil {
		t.Fatal(err)
	}
	<-sixActive
	if _, err := cancelMgr.CancelTransfer(cJob.ID); err != nil {
		t.Fatal(err)
	}
	if msg := waitNotice(t, notified); !strings.Contains(msg, "canceled") || !strings.Contains(msg, "(0/8 files)") {
		t.Fatalf("cancel notice = %q", msg)
	}
	cancelHandle.mu.Lock()
	if cancelHandle.failMsg != "canceled" || cancelHandle.failErr != nil {
		t.Fatalf("cancelHandle = %+v", cancelHandle)
	}
	cancelHandle.mu.Unlock()

	// Core shutdown stops directory transfer silently without Fail or Notify.
	shutCtx, shutCancel := context.WithCancel(t.Context())
	shutStarted := make(chan struct{})
	var shutOnce sync.Once
	shutHandle := &spyProgressHandle{}
	shutNotified := make(chan string, 1)
	shutMgr := manager.New(manager.Dependencies{
		Files: &scriptTransfer{fn: func(ctx context.Context, _, _ string, _ bool, _ string) (nodes.TransferResult, error) {
			shutOnce.Do(func() { close(shutStarted) })
			<-ctx.Done()
			return nodes.TransferResult{}, ctx.Err()
		}},
		Actions:       twoFiles,
		WorkCtx:       shutCtx,
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) { return shutHandle, nil },
		Notify:        func(_ context.Context, text string) { shutNotified <- text },
	})
	shutJob, err := shutMgr.StartTransfer(t.Context(), "laptop", "/dir", "nas", "/dst", false)
	if err != nil {
		t.Fatal(err)
	}
	<-shutStarted
	shutCancel()
	shutMgr.Close()
	if st, err := shutMgr.TransferStatus(shutJob.ID); err != nil || st[0].State != manager.TransferCanceled {
		t.Fatalf("shutdown status = %+v, %v", st, err)
	}
	select {
	case unexpected := <-shutNotified:
		t.Fatalf("unexpected notify on shutdown: %q", unexpected)
	default:
	}

	// File failure mid-directory reports failing relative path and completed count.
	failHandle := &spyProgressHandle{}
	firstDone := make(chan struct{})
	failMgr := manager.New(manager.Dependencies{
		Files: &scriptTransfer{fn: func(ctx context.Context, srcPath, _ string, _ bool, _ string) (nodes.TransferResult, error) {
			if strings.HasSuffix(srcPath, "1.bin") {
				defer close(firstDone)
				return nodes.TransferResult{BytesWritten: 10, Via: "relay"}, nil
			}
			select {
			case <-firstDone:
			case <-ctx.Done():
				return nodes.TransferResult{}, ctx.Err()
			}
			return nodes.TransferResult{}, errors.New("permission denied")
		}},
		Actions:       twoFiles,
		WorkCtx:       t.Context(),
		StartProgress: func(context.Context, string) (channel.ProgressHandle, error) { return failHandle, nil },
		Notify:        func(_ context.Context, text string) { notified <- text },
	})
	t.Cleanup(failMgr.Close)
	failJob, err := failMgr.StartTransfer(t.Context(), "laptop", "/dir", "nas", "/dst", false)
	if err != nil {
		t.Fatal(err)
	}
	msg := waitNotice(t, notified)
	for _, want := range []string{"failed", "2.bin (1/2)", "permission denied"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("fail notice %q missing %q", msg, want)
		}
	}
	if st, err := failMgr.TransferStatus(failJob.ID); err != nil || st[0].State != manager.TransferFailed || st[0].FilesDone != 1 {
		t.Fatalf("fail status = %+v, %v", st, err)
	}
	failHandle.mu.Lock()
	if !strings.Contains(failHandle.failMsg, "2.bin (1/2)") {
		t.Fatalf("failHandle.failMsg = %q", failHandle.failMsg)
	}
	failHandle.mu.Unlock()
}
