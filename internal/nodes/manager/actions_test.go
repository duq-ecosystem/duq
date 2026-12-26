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
	listRes    nodes.ListDirResult
	listErr    error
	execNode   nodes.Name
	execCmd    string
	execDir    string
	execTimout int32
	execRes    nodes.ExecResult
	execErr    error
}

func (f *fakeActions) ListDir(_ context.Context, name nodes.Name, path string, recursive bool, maxEntries int32, _ string) (nodes.ListDirResult, error) {
	f.listNode, f.listPath, f.listRec, f.listMax = name, path, recursive, maxEntries
	return f.listRes, f.listErr
}

func (f *fakeActions) ExecCommand(_ context.Context, name nodes.Name, command, workdir string, timeoutSeconds int32, _ string) (nodes.ExecResult, error) {
	f.execNode, f.execCmd, f.execDir, f.execTimout = name, command, workdir, timeoutSeconds
	return f.execRes, f.execErr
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
	mgr := manager.New(manager.Dependencies{Actions: fa})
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

	// Valid ExecCommand call.
	execOut, err := execTool.Call(t.Context(), json.RawMessage(`{"node":"gaming-pc","command":"ls","workdir":"/tmp","timeout_seconds":20}`))
	if err != nil || execOut.IsError {
		t.Fatalf("node_exec Call() = %+v, %v", execOut, err)
	}
	for _, want := range []string{"exit_code=2", "stdout:\nhello\n", "stderr:\nwarn\n", "[output truncated]"} {
		if !strings.Contains(execOut.Content, want) {
			t.Fatalf("node_exec content missing %q:\n%s", want, execOut.Content)
		}
	}
	if fa.execNode.String() != "gaming-pc" || fa.execCmd != "ls" || fa.execDir != "/tmp" || fa.execTimout != 20 {
		t.Fatalf("ExecCommand args = %+v", fa)
	}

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
