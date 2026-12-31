package manager_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/manager"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type fakeActions struct {
	listNode   nodes.Name
	listPath   string
	listRec    bool
	listMax    int32
	listReqIDs []string
	listRes    nodes.ListDirResult
	listErr    error
	execNode   nodes.Name
	execCmd    string
	execDir    string
	execTimout int32
	execReqIDs []string
	execRes    nodes.ExecResult
	execErr    error
}

func (f *fakeActions) ListDir(_ context.Context, name nodes.Name, path string, recursive bool, maxEntries int32, reqID string) (nodes.ListDirResult, error) {
	f.listNode, f.listPath, f.listRec, f.listMax = name, path, recursive, maxEntries
	f.listReqIDs = append(f.listReqIDs, reqID)
	return f.listRes, f.listErr
}

func (f *fakeActions) ExecCommand(_ context.Context, name nodes.Name, command, workdir string, timeoutSeconds int32, reqID string) (nodes.ExecResult, error) {
	f.execNode, f.execCmd, f.execDir, f.execTimout = name, command, workdir, timeoutSeconds
	f.execReqIDs = append(f.execReqIDs, reqID)
	return f.execRes, f.execErr
}

func assertUniqueToolReqIDs(t *testing.T, prefix string, ids []string, wantCount int) {
	t.Helper()
	if len(ids) != wantCount {
		t.Fatalf("len(reqIDs) for %q = %d, want %d (%v)", prefix, len(ids), wantCount, ids)
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		suffix, ok := strings.CutPrefix(id, prefix)
		if !ok || suffix == "" {
			t.Fatalf("request ID %q missing non-empty suffix after prefix %q", id, prefix)
		}
		if seen[id] {
			t.Fatalf("duplicate request ID %q in %v", id, ids)
		}
		seen[id] = true
	}
}

// Pipeline: Manager exposes node_list_dir and node_exec tools without approval
func TestPipelineManagerExposesNodeListDirAndNodeExecToolsWithoutApproval(t *testing.T) {
	t.Parallel()

	fa := &fakeActions{
		listRes: nodes.ListDirResult{
			RootPath:  "/home/u",
			Truncated: true,
			Entries: []nodes.DirEntry{
				{Path: "/home/u/Games", Name: "Games", IsDir: true, Size: 4096},
				{Path: "/home/u/notes.txt", Name: "notes.txt", IsDir: false, Size: 12},
			},
		},
		execRes: nodes.ExecResult{
			ExitCode:  2,
			Stdout:    "hello\n",
			Stderr:    "warn\n",
			Truncated: true,
		},
	}
	ctrl := &fakeControl{}
	mgr := manager.New(manager.Dependencies{Actions: fa, Control: ctrl, Revision: "rev-2"})
	toolList, err := mgr.Tools()
	if err != nil {
		t.Fatalf("Tools() error = %v", err)
	}
	byName := make(map[string]tools.Tool, len(toolList))
	for _, tl := range toolList {
		byName[tl.Name] = tl
	}

	listTool, ok := byName["node_list_dir"]
	if !ok {
		t.Fatal("node_list_dir tool not found")
	}
	if listTool.Consequences || listTool.Card != nil {
		t.Fatal("node_list_dir must not require approval")
	}
	execTool, ok := byName["node_exec"]
	if !ok {
		t.Fatal("node_exec tool not found")
	}
	if execTool.Consequences || execTool.Card != nil {
		t.Fatal("node_exec must not require approval")
	}

	// Valid ListDir call.
	res, err := listTool.Call(t.Context(), json.RawMessage(`{"node":"gaming-pc","path":"/home/u","recursive":true,"max_entries":50}`))
	if err != nil || res.IsError {
		t.Fatalf("node_list_dir Call() = %+v, %v", res, err)
	}
	for _, want := range []string{"root=/home/u", "[dir] 4096 /home/u/Games", "[file] 12 /home/u/notes.txt", "(truncated)"} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("node_list_dir content missing %q:\n%s", want, res.Content)
		}
	}
	if fa.listNode.String() != "gaming-pc" || fa.listPath != "/home/u" || !fa.listRec || fa.listMax != 50 {
		t.Fatalf("ListDir args = %+v", fa)
	}

	// Empty directory output.
	fa.listRes = nodes.ListDirResult{RootPath: "/empty"}
	emptyRes, err := listTool.Call(t.Context(), json.RawMessage(`{"node":"gaming-pc"}`))
	if err != nil || emptyRes.IsError || !strings.Contains(emptyRes.Content, "(empty)") {
		t.Fatalf("node_list_dir(empty) = %+v, %v", emptyRes, err)
	}

	// Non-zero exit code returns IsError: true while preserving formatted output.
	execOut, err := execTool.Call(t.Context(), json.RawMessage(`{"node":"gaming-pc","command":"ls","workdir":"/tmp","timeout_seconds":20}`))
	if err != nil || !execOut.IsError {
		t.Fatalf("node_exec(exit=2) Call() = %+v, %v, want IsError=true", execOut, err)
	}
	for _, want := range []string{"exit_code=2", "stdout:\nhello\n", "stderr:\nwarn\n", "[output truncated]"} {
		if !strings.Contains(execOut.Content, want) {
			t.Fatalf("node_exec content missing %q:\n%s", want, execOut.Content)
		}
	}
	if fa.execNode.String() != "gaming-pc" || fa.execCmd != "ls" || fa.execDir != "/tmp" || fa.execTimout != 20 {
		t.Fatalf("ExecCommand args = %+v", fa)
	}

	// Negative exit code also returns IsError: true.
	fa.execRes = nodes.ExecResult{ExitCode: -1, Stderr: "killed\n"}
	negOut, err := execTool.Call(t.Context(), json.RawMessage(`{"node":"gaming-pc","command":"kill -9 $$"}`))
	if err != nil || !negOut.IsError || !strings.Contains(negOut.Content, "exit_code=-1") {
		t.Fatalf("node_exec(exit=-1) Call() = %+v, %v, want IsError=true", negOut, err)
	}

	// Zero exit code succeeds with IsError: false.
	fa.execRes = nodes.ExecResult{ExitCode: 0, Stdout: "ok\n"}
	okOut, err := execTool.Call(t.Context(), json.RawMessage(`{"node":"gaming-pc","command":"echo ok"}`))
	if err != nil || okOut.IsError || !strings.Contains(okOut.Content, "exit_code=0") {
		t.Fatalf("node_exec(exit=0) Call() = %+v, %v, want ok", okOut, err)
	}

	assertUniqueToolReqIDs(t, "tool:list_dir:gaming-pc:", fa.listReqIDs, 2)
	assertUniqueToolReqIDs(t, "tool:exec:gaming-pc:", fa.execReqIDs, 3)

	// Upgrade tool also emits a unique request ID on every call.
	upgradeTool, ok := byName["nodes_upgrade"]
	if !ok {
		t.Fatal("nodes_upgrade tool not found")
	}
	for range 2 {
		upOut, upErr := upgradeTool.Call(t.Context(), json.RawMessage(`{"name":"gaming-pc"}`))
		if upErr != nil || upOut.IsError {
			t.Fatalf("nodes_upgrade Call() = %+v, %v", upOut, upErr)
		}
	}
	assertUniqueToolReqIDs(t, "tool:gaming-pc:", ctrl.upgradeReqIDs, 2)

	// Error and schema-validation paths.
	noActions := manager.New(manager.Dependencies{})
	if _, err := noActions.ListDir(t.Context(), "pc", "", false, 0, "r1"); err == nil {
		t.Fatal("ListDir(no actions) expected error")
	}
	if _, err := noActions.ExecCommand(t.Context(), "pc", "echo", "", 0, "r2"); err == nil {
		t.Fatal("ExecCommand(no actions) expected error")
	}
	if _, err := mgr.ListDir(t.Context(), "BAD!", "", false, 0, "r3"); err == nil {
		t.Fatal("ListDir(bad node) expected error")
	}
	if _, err := mgr.ExecCommand(t.Context(), "BAD!", "echo", "", 0, "r4"); err == nil {
		t.Fatal("ExecCommand(bad node) expected error")
	}
	if _, err := mgr.ExecCommand(t.Context(), "pc", "   ", "", 0, "r5"); err == nil {
		t.Fatal("ExecCommand(empty command) expected error")
	}
	if r, err := listTool.Call(t.Context(), json.RawMessage(`{"node":123}`)); err != nil || !r.IsError {
		t.Fatalf("node_list_dir(bad schema) = %+v, %v", r, err)
	}
	if r, err := execTool.Call(t.Context(), json.RawMessage(`{"node":123}`)); err != nil || !r.IsError {
		t.Fatalf("node_exec(bad schema) = %+v, %v", r, err)
	}
	fa.listErr = context.DeadlineExceeded
	if r, err := listTool.Call(t.Context(), json.RawMessage(`{"node":"pc"}`)); err != nil || !r.IsError {
		t.Fatalf("node_list_dir(err) = %+v, %v", r, err)
	}
	fa.execErr = context.DeadlineExceeded
	if r, err := execTool.Call(t.Context(), json.RawMessage(`{"node":"pc","command":"sleep 9"}`)); err != nil || !r.IsError {
		t.Fatalf("node_exec(err) = %+v, %v", r, err)
	}
}
