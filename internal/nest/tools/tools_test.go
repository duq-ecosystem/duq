package tools_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nest/nesttest"
	nesttools "github.com/duq-ecosystem/duq/internal/nest/tools"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type singleSource struct {
	tool tools.Tool
}

func (s singleSource) List(context.Context) ([]tools.Tool, error)    { return []tools.Tool{s.tool}, nil }
func (s singleSource) Groups(context.Context) ([]tools.Group, error) { return nil, nil }

// Pipeline: Built-in bash tool runs on connected nest without approval and reports disconnected nest
func TestPipelineBuiltInBashToolRunsOnConnectedNestWithoutApprovalAndReportsDisconnectedNest(t *testing.T) {
	t.Parallel()

	if _, err := nesttools.Bash(nil); err == nil {
		t.Fatal("Bash(nil) = nil, want error")
	}

	mem := nesttest.New()
	bashTool, err := nesttools.Bash(mem)
	if err != nil {
		t.Fatalf("Bash() error = %v", err)
	}
	if bashTool.Name != "bash" || bashTool.Consequences || bashTool.Card != nil {
		t.Fatalf("unexpected tool metadata: name=%q consequences=%t hasCard=%t", bashTool.Name, bashTool.Consequences, bashTool.Card != nil)
	}

	var pending []approval.Pending
	gate := approval.NewGate(singleSource{tool: bashTool})
	listed, err := gate.ForTurn(func(p approval.Pending) { pending = append(pending, p) }).List(t.Context())
	if err != nil || len(listed) != 1 {
		t.Fatalf("gate List() = (%d, %v), want 1 tool", len(listed), err)
	}
	gated := listed[0]

	// Disconnected nest returns IsError: true without crashing the step.
	discRes, err := gated.Call(t.Context(), json.RawMessage(`{"command":"uptime"}`))
	if err != nil || !discRes.IsError || !strings.Contains(discRes.Content, "not connected") {
		t.Fatalf("disconnected Call() = (%+v, %v), want not connected error result", discRes, err)
	}

	// Invalid arguments (missing command, empty command, unknown property) return IsError: true.
	for _, raw := range []string{`{}`, `{"command":"   "}`, `{"command":"ls","extra":1}`} {
		badRes, callErr := gated.Call(t.Context(), json.RawMessage(raw))
		if callErr != nil || !badRes.IsError {
			t.Fatalf("Call(%s) = (%+v, %v), want IsError=true", raw, badRes, callErr)
		}
	}

	// Connected nest executes directly through gate with zero pending approvals.
	mem.Connect(nesttest.Peer{
		Version:    "rev-1",
		ExecResult: nest.ExecResult{ExitCode: 0, Stdout: "up 5 days\n", Stderr: "note\n", Truncated: true},
	})
	okRes, err := gated.Call(t.Context(), json.RawMessage(`{"command":"uptime","workdir":"/opt/duq","timeout_seconds":30,"background":true}`))
	if err != nil || okRes.IsError {
		t.Fatalf("connected Call() = (%+v, %v), want ok", okRes, err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending approvals = %+v, want none", pending)
	}
	for _, sub := range []string{"exit_code=0", "stdout:\nup 5 days", "stderr:\nnote", "[output truncated]"} {
		if !strings.Contains(okRes.Content, sub) {
			t.Fatalf("Call() content %q missing %q", okRes.Content, sub)
		}
	}
	executed := mem.Executed()
	if len(executed) != 1 || executed[0].Command != "uptime" || executed[0].Workdir != "/opt/duq" || executed[0].TimeoutSeconds != 30 || !executed[0].Background {
		t.Fatalf("Executed() = %+v", executed)
	}

	// Non-zero and signal/interrupted (-1) exit codes return IsError: true while keeping formatted output and unique request IDs.
	for _, tc := range []struct {
		name     string
		cmd      string
		exitCode int32
		wantCode string
	}{
		{name: "nonzero", cmd: `{"command":"exit 2"}`, exitCode: 2, wantCode: "exit_code=2"},
		{name: "signal", cmd: `{"command":"kill -TERM $$"}`, exitCode: -1, wantCode: "exit_code=-1"},
	} {
		mem.Connect(nesttest.Peer{
			Version:    "rev-1",
			ExecResult: nest.ExecResult{ExitCode: tc.exitCode, Stdout: "partial\n", Stderr: "boom\n"},
		})
		failRes, callErr := gated.Call(t.Context(), json.RawMessage(tc.cmd))
		if callErr != nil || !failRes.IsError {
			t.Fatalf("%s Call() = (%+v, %v), want IsError=true", tc.name, failRes, callErr)
		}
		for _, sub := range []string{tc.wantCode, "stdout:\npartial", "stderr:\nboom"} {
			if !strings.Contains(failRes.Content, sub) {
				t.Fatalf("%s Call() content %q missing %q", tc.name, failRes.Content, sub)
			}
		}
	}

	executed = mem.Executed()
	if len(executed) != 3 {
		t.Fatalf("len(Executed()) = %d, want 3", len(executed))
	}
	seenIDs := make(map[string]bool, len(executed))
	for i, req := range executed {
		if !strings.HasPrefix(req.RequestID, "bash:") || len(req.RequestID) <= len("bash:") {
			t.Fatalf("Executed()[%d].RequestID = %q, want non-empty bash: suffix", i, req.RequestID)
		}
		if seenIDs[req.RequestID] {
			t.Fatalf("duplicate RequestID %q in %+v", req.RequestID, executed)
		}
		seenIDs[req.RequestID] = true
	}
}
