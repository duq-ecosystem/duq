package manager

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

func TestDirTransferPathHelpers(t *testing.T) {
	t.Parallel()

	relCases := []struct {
		root, entry, want string
		wantErr           bool
	}{
		{"/home/danny/Mods", "/home/danny/Mods/CAS/hair.package", "CAS/hair.package", false},
		{"/home/danny/Mods/", "/home/danny/Mods/a.package", "a.package", false},
		{"/", "/etc/hosts", "etc/hosts", false},
		{`C:\Users\danny\Mods`, `c:\Users\danny\Mods\Script\mc.ts4script`, "Script/mc.ts4script", false},
		{`C:\Users\danny\Mods\`, `C:\Users\danny\Mods\a.package`, "a.package", false},
		{"/home/danny/Mods", "/home/danny/Other/a.package", "", true},
		{"/home/danny/Mods", "/home/danny/Mods/../secret", "", true},
		{"/home/danny/Mods", "/home/danny/Mods/./a", "", true},
		{"/home/danny/Mods", "/home/danny/Mods/a//b", "", true},
		{"/home/danny/Mods", "/home/danny/Mods/", "", true},
		{"/home/danny/Mods", "/home/danny/Mods", "", true},
	}
	for _, tc := range relCases {
		got, err := relativeEntryPath(tc.root, tc.entry)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("relativeEntryPath(%q, %q) = %q, want error", tc.root, tc.entry, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("relativeEntryPath(%q, %q) = (%q, %v), want %q", tc.root, tc.entry, got, err, tc.want)
		}
	}

	joinCases := []struct {
		dst, rel, want string
	}{
		{`C:\Users\danny\Mods`, "CAS/hair.package", `C:\Users\danny\Mods\CAS\hair.package`},
		{`C:\Users\danny\Mods\`, "CAS/hair.package", `C:\Users\danny\Mods\CAS\hair.package`},
		{`C:\`, "CAS/hair.package", `C:\CAS\hair.package`},
		{`C:/Users/danny/Mods`, "CAS/hair.package", `C:\Users\danny\Mods\CAS\hair.package`},
		{"/home/danny/Mods", "CAS/hair.package", "/home/danny/Mods/CAS/hair.package"},
		{"/home/danny/Mods/", "CAS/hair.package", "/home/danny/Mods/CAS/hair.package"},
		{"/", "a/b.txt", "/a/b.txt"},
	}
	for _, tc := range joinCases {
		if got := joinDestPath(tc.dst, tc.rel); got != tc.want {
			t.Fatalf("joinDestPath(%q, %q) = %q, want %q", tc.dst, tc.rel, got, tc.want)
		}
	}

	for _, tc := range []struct{ in, want string }{
		{"/home/danny/Mods/", "Mods"},
		{`C:\Users\danny\Mods\`, "Mods"},
		{"/", "/"},
		{`C:\`, `C:\`},
	} {
		if got := dirBase(tc.in); got != tc.want {
			t.Fatalf("dirBase(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if got := dirDetail(2, 5, "a/b.txt", ""); got != "file 2/5 · a/b.txt" {
		t.Fatalf("dirDetail(no via) = %q", got)
	}
	if got := dirDetail(2, 5, "a/b.txt", "lan"); got != "file 2/5 · a/b.txt · via=lan" {
		t.Fatalf("dirDetail(lan) = %q", got)
	}
	if got := dirDetail(2, 5, "", ""); got != "file 2/5" {
		t.Fatalf("dirDetail(empty rel) = %q", got)
	}
	if got := firstNonEmpty("  ", "/fallback"); got != "/fallback" {
		t.Fatalf("firstNonEmpty = %q", got)
	}

	var tr trackedTransfer
	tr.recordRouteLocked("")
	if tr.via != "" {
		t.Fatalf("empty route mutated via to %q", tr.via)
	}
	tr.recordRouteLocked("custom")
	if tr.via != "custom" {
		t.Fatalf("custom route = %q", tr.via)
	}
	tr.recordRouteLocked("lan")
	if tr.via != "lan" {
		t.Fatalf("lan route = %q", tr.via)
	}
	tr.recordRouteLocked("relay")
	if tr.via != "lan+relay" {
		t.Fatalf("lan+relay route = %q", tr.via)
	}

	runningDir := formatTransferJob(TransferJob{
		ID: "tr-dir", SourceNode: "laptop", SourcePath: "/Mods", DestNode: "pc", DestPath: `C:\Mods`,
		IsDir: true, FilesDone: 1, FilesTotal: 4, CurrentFile: "CAS/hair.package",
		State: TransferRunning, BytesTransferred: 50, TotalBytes: 200, Via: "lan",
	})
	for _, want := range []string{"25% (50/200 bytes", "1/4 files", "file=CAS/hair.package", "via=lan"} {
		if !strings.Contains(runningDir, want) {
			t.Fatalf("runningDir %q missing %q", runningDir, want)
		}
	}
}

func TestDirTransferRetryAndPartitionHelpers(t *testing.T) {
	t.Parallel()

	// Retry succeeds after ErrNotConnected and ErrDisconnected.
	attempts := 0
	res, err := retryDirList(t.Context(), func(context.Context) (nodes.ListDirResult, error) {
		attempts++
		switch attempts {
		case 1:
			return nodes.ListDirResult{}, nodes.ErrNotConnected
		case 2:
			return nodes.ListDirResult{}, nodes.ErrDisconnected
		default:
			return nodes.ListDirResult{RootPath: "/ok"}, nil
		}
	}, time.Millisecond, 2*time.Millisecond, 3)
	if err != nil || res.RootPath != "/ok" || attempts != 3 {
		t.Fatalf("retryDirList(success) = (%+v, %v, attempts=%d)", res, err, attempts)
	}

	// Non-retriable error stops immediately.
	attempts = 0
	boom := errors.New("not a dir")
	if _, err := retryDirList(t.Context(), func(context.Context) (nodes.ListDirResult, error) {
		attempts++
		return nodes.ListDirResult{}, boom
	}, time.Millisecond, 2*time.Millisecond, 3); !errors.Is(err, boom) || attempts != 1 {
		t.Fatalf("retryDirList(non-retriable) = (%v, attempts=%d)", err, attempts)
	}

	// Exhausting maxRetries returns the last retriable error.
	attempts = 0
	if _, err := retryDirList(t.Context(), func(context.Context) (nodes.ListDirResult, error) {
		attempts++
		return nodes.ListDirResult{}, nodes.ErrNotConnected
	}, time.Millisecond, 2*time.Millisecond, 2); !errors.Is(err, nodes.ErrNotConnected) || attempts != 3 {
		t.Fatalf("retryDirList(exhausted) = (%v, attempts=%d)", err, attempts)
	}

	// Canceled context stops retry loop during backoff.
	ctx, cancel := context.WithCancel(t.Context())
	if _, err := retryDirList(ctx, func(context.Context) (nodes.ListDirResult, error) {
		cancel()
		return nodes.ListDirResult{}, nodes.ErrNotConnected
	}, time.Second, time.Second, 3); !errors.Is(err, context.Canceled) {
		t.Fatalf("retryDirList(canceled) = %v, want context.Canceled", err)
	}

	if got := dirRetryDelay(4, 2*time.Millisecond, 5*time.Millisecond); got != 5*time.Millisecond {
		t.Fatalf("dirRetryDelay(cap) = %v, want 5ms", got)
	}

	// partitionPendingFiles skips matching non-zero files and files completed in an earlier attempt.
	pending, skippedBytes, skippedFiles := partitionPendingFiles([]dirTransferFile{
		{rel: "a", size: 100},
		{rel: "b", size: 0},
		{rel: "c", size: 200},
		{rel: "d", size: 50},
	}, map[string]int64{"a": 100, "b": 0, "c": 199}, nil)
	if skippedFiles != 1 || skippedBytes != 100 || len(pending) != 3 {
		t.Fatalf("partitionPendingFiles = (pending=%d, bytes=%d, files=%d)", len(pending), skippedBytes, skippedFiles)
	}
	pending2, skippedBytes2, skippedFiles2 := partitionPendingFiles([]dirTransferFile{
		{rel: "b", size: 0},
		{rel: "d", size: 50},
	}, map[string]int64{}, map[string]bool{"b": true})
	if skippedFiles2 != 1 || skippedBytes2 != 0 || len(pending2) != 1 {
		t.Fatalf("partitionPendingFiles(completedRel) = (pending=%d, bytes=%d, files=%d)", len(pending2), skippedBytes2, skippedFiles2)
	}

	// listExistingSizes returns empty map when Actions is nil.
	mgr := New(Dependencies{})
	dst, err := nodes.ParseName("pc")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := mgr.listExistingSizes(t.Context(), dst, "/dst", "r"); err != nil || len(got) != 0 {
		t.Fatalf("listExistingSizes(nil Actions) = (%v, %v)", got, err)
	}
}
