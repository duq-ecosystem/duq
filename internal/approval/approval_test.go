package approval_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// recorder records the approvals of a turn, or fails with err when it is not nil.
type recorder struct {
	recorded []approval.Pending
	err      error
}

func (r *recorder) Record(_ context.Context, p approval.Pending) error {
	r.recorded = append(r.recorded, p)
	return r.err
}

// gated returns the tools in memory, read_note free, delete_note with consequences and connect with consequences and
// a card, and their gate.
func gated() (*approval.Gate, *toolstest.Memory) {
	mem := toolstest.New()
	echo := func(done string) toolstest.Handler {
		return func(_ context.Context, args json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: done + " " + string(args)}, nil
		}
	}
	mem.Add(tools.Tool{Name: "read_note", Description: "Read a note"}, echo("read"))
	mem.Add(tools.Tool{Name: "delete_note", Description: "Delete a note", Consequences: true}, echo("deleted"))
	mem.Add(tools.Tool{Name: "connect", Description: "Connect a server", Consequences: true,
		Card: func(_ context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
			if string(arguments) == `{"server":"unknown"}` {
				return "", nil, "unknown is not known", nil
			}
			return "Connect Notes", json.RawMessage(`{"server":"notes","connector":"resolved"}`), "", nil
		}}, nil)
	return approval.NewGate(mem), mem
}

func TestTheGateRunsAFreeCallAndRecordsAGatedOne(t *testing.T) {
	t.Parallel()
	asked := tools.Result{Content: "Confirmation requested from the owner in the chat; the action has not run yet."}
	pending := func(tool, description, arguments string) []approval.Pending {
		return []approval.Pending{{ID: "1-1", Tool: tool, Description: description, Arguments: json.RawMessage(arguments)}}
	}
	for _, c := range []struct {
		name, tool, arguments string
		want                  tools.Result
		called                []toolstest.Call
		recorded              []approval.Pending
	}{
		{"a free tool runs", "read_note", `{"path":"daily.md"}`, tools.Result{Content: `read {"path":"daily.md"}`},
			[]toolstest.Call{{Name: "read_note", Arguments: json.RawMessage(`{"path":"daily.md"}`)}}, nil},
		{"a tool with consequences never bypasses the gate", "delete_note", "{\n  \"path\": \"a.md\"\n}", asked,
			nil, pending("delete_note", "Delete a note", `{"path":"a.md"}`)},
		{"Pipeline: A call without arguments is frozen as an empty object", "delete_note", "", asked,
			nil, pending("delete_note", "Delete a note", `{}`)},
		{"the card is what the owner approves", "connect", `{"server":"notes"}`, asked,
			nil, pending("connect", "Connect Notes", `{"server":"notes","connector":"resolved"}`)},
		{"the card's refusal is told", "connect", `{"server":"unknown"}`, tools.Result{Content: "unknown is not known", IsError: true}, nil, nil},
		{"an unknown tool is refused", "drop_db", `{}`, tools.UnknownTool("drop_db"), nil, nil},
		{"Pipeline: Arguments that are not JSON are refused by the gate", "delete_note", `{bad`,
			tools.Result{Content: `invalid arguments for tool "delete_note": invalid character 'b' looking for beginning of object key string`, IsError: true}, nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			gate, mem := gated()
			rec := &recorder{}

			got, err := gate.ForTurn(rec, func() string { return "1-1" }).Call(t.Context(), c.tool, json.RawMessage(c.arguments))

			if err != nil || got != c.want || !reflect.DeepEqual(mem.Calls(), append([]toolstest.Call{}, c.called...)) || !reflect.DeepEqual(rec.recorded, c.recorded) {
				t.Fatalf("Call returned %+v, %v, called %+v and recorded %+v; want %+v, called %+v and recorded %+v",
					got, err, mem.Calls(), rec.recorded, c.want, c.called, c.recorded)
			}
		})
	}
}

func TestPipelineARecorderThatFailsFailsTheCall(t *testing.T) {
	t.Parallel()
	gate, mem := gated()
	failed := errors.New("record failed")

	if _, err := gate.ForTurn(&recorder{err: failed}, func() string { return "1-1" }).Call(t.Context(), "delete_note", nil); !errors.Is(err, failed) || len(mem.Calls()) != 0 {
		t.Fatalf("Call returned %v and called %+v, want %v and no call", err, mem.Calls(), failed)
	}
}

func TestExecuteApprovedRunsTheFrozenCall(t *testing.T) {
	t.Parallel()
	gate, mem := gated()

	got, err := gate.ExecuteApproved(t.Context(), approval.Pending{ID: "1-1", Tool: "delete_note", Arguments: json.RawMessage(`{"path":"old.md"}`)})

	want := []toolstest.Call{{Name: "delete_note", Arguments: json.RawMessage(`{"path":"old.md"}`)}}
	if err != nil || got.Content != `deleted {"path":"old.md"}` || !reflect.DeepEqual(mem.Calls(), want) {
		t.Fatalf("ExecuteApproved returned %+v, %v and called %+v; want the frozen call once", got, err, mem.Calls())
	}
}

func TestGateViewKeepsToolsContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(*testing.T) tools.Provider {
		gate, _ := gated()
		return gate.ForTurn(&recorder{}, func() string { return "1-1" })
	})
}
