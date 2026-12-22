package approval_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// recorder records the approvals of a turn.
type recorder struct {
	recorded []approval.Pending
}

func (r *recorder) Record(p approval.Pending) {
	r.recorded = append(r.recorded, p)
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
		{
			name: "a_free_tool_runs", tool: "read_note", arguments: `{"path":"daily.md"}`,
			want:   tools.Result{Content: `read {"path":"daily.md"}`},
			called: []toolstest.Call{{Name: "read_note", Arguments: json.RawMessage(`{"path":"daily.md"}`)}},
		},
		{
			name: "a_tool_with_consequences_never_bypasses_the_gate", tool: "delete_note", arguments: "{\n  \"path\": \"a.md\"\n}",
			want: asked, recorded: pending("delete_note", "Delete a note", `{"path":"a.md"}`),
		},
		{
			name: "Pipeline_A_call_without_arguments_is_frozen_as_an_empty_object", tool: "delete_note", arguments: "",
			want: asked, recorded: pending("delete_note", "Delete a note", `{}`),
		},
		{
			name: "the_card_is_what_the_owner_approves", tool: "connect", arguments: `{"server":"notes"}`,
			want: asked, recorded: pending("connect", "Connect Notes", `{"server":"notes","connector":"resolved"}`),
		},
		{
			name: "the_cards_refusal_is_told", tool: "connect", arguments: `{"server":"unknown"}`,
			want: tools.Result{Content: "unknown is not known", IsError: true},
		},
		{name: "an_unknown_tool_is_refused", tool: "drop_db", arguments: `{}`, want: tools.UnknownTool("drop_db")},
		{
			name: "Pipeline_Arguments_that_are_not_JSON_are_refused_by_the_gate", tool: "delete_note", arguments: `{bad`,
			want: tools.Result{
				Content: `invalid arguments for tool "delete_note": invalid character 'b' looking for beginning of object key string`,
				IsError: true,
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			gate, mem := gated()
			rec := &recorder{}

			got, err := gate.ForTurn(rec, func() string { return "1-1" }).Call(t.Context(), c.tool, json.RawMessage(c.arguments))

			if err != nil || got != c.want || !reflect.DeepEqual(mem.Calls(), append([]toolstest.Call{}, c.called...)) || !reflect.DeepEqual(rec.recorded, c.recorded) {
				t.Errorf("Call(%s, %s) = %+v, %v, called %+v and recorded %+v; want %+v, nil, called %+v and recorded %+v",
					c.tool, c.arguments, got, err, mem.Calls(), rec.recorded, c.want, c.called, c.recorded)
			}
		})
	}
}

func TestACallWithConsequencesIsRecordedFrozenAndItsProviderIsNotCalled(t *testing.T) {
	t.Parallel()
	gate, mem := gated()
	rec := &recorder{}

	got, err := gate.ForTurn(rec, func() string { return "7-1" }).Call(t.Context(), "delete_note", json.RawMessage(`{ "path" : "old.md" }`))

	want := []approval.Pending{{ID: "7-1", Tool: "delete_note", Description: "Delete a note", Arguments: json.RawMessage(`{"path":"old.md"}`)}}
	confirmation := tools.Result{Content: "Confirmation requested from the owner in the chat; the action has not run yet."}
	if err != nil || got != confirmation || !reflect.DeepEqual(rec.recorded, want) || len(mem.Calls()) != 0 {
		t.Errorf("Call(delete_note) = %+v, %v, recorded %+v and called %+v; want %+v, nil, recorded %+v and no call",
			got, err, rec.recorded, mem.Calls(), confirmation, want)
	}
}

func TestExecuteApprovedRunsTheFrozenCall(t *testing.T) {
	t.Parallel()
	gate, mem := gated()

	got, err := gate.ExecuteApproved(t.Context(), approval.Pending{ID: "1-1", Tool: "delete_note", Arguments: json.RawMessage(`{"path":"old.md"}`)})

	wantResult := tools.Result{Content: `deleted {"path":"old.md"}`}
	want := []toolstest.Call{{Name: "delete_note", Arguments: json.RawMessage(`{"path":"old.md"}`)}}
	if err != nil || got != wantResult || !reflect.DeepEqual(mem.Calls(), want) {
		t.Errorf("ExecuteApproved(delete_note) = %+v, %v and called %+v; want %+v, nil and called %+v",
			got, err, mem.Calls(), wantResult, want)
	}
}

func TestGateViewKeepsToolsContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(*testing.T) tools.Provider {
		gate, _ := gated()
		return gate.ForTurn(&recorder{}, func() string { return "1-1" })
	})
}
