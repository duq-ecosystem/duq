package manager

import (
	"strings"
	"testing"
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
