package approval

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// gated returns the tools in memory, read_note free, delete_note with consequences and connect with consequences and
// a card, and their gate.
func gated() (*Gate, *toolstest.Memory) {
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
	return NewGate(mem), mem
}

func TestTheGateRunsAFreeCallAndRecordsAGatedOne(t *testing.T) {
	t.Parallel()
	asked := tools.Result{Content: "Confirmation requested from the owner in the chat; the action has not run yet."}
	pending := func(tool, description, arguments string) []Pending {
		return []Pending{{Tool: tool, Description: description, Arguments: json.RawMessage(arguments)}}
	}
	for _, c := range []struct {
		name, tool, arguments string
		want                  tools.Result
		called                []toolstest.Call
		recorded              []Pending
	}{
		{
			name: "a_free_tool_runs", tool: "read_note", arguments: `{"path":"daily.md"}`,
			want:   tools.Result{Content: `read {"path":"daily.md"}`},
			called: []toolstest.Call{{Name: "read_note", Arguments: json.RawMessage(`{"path":"daily.md"}`)}},
		},
		{
			// Pipeline: A tool with consequences never bypasses the gate.
			name: "Pipeline_A_call_with_consequences_is_recorded_frozen_and_its_provider_is_not_called", tool: "delete_note",
			arguments: `{ "path" : "old.md" }`, want: asked, recorded: pending("delete_note", "Delete a note", `{"path":"old.md"}`),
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
			var recorded []Pending

			got, err := gate.ForTurn(func(p Pending) { recorded = append(recorded, p) }).Call(t.Context(), c.tool, json.RawMessage(c.arguments))

			if err != nil || got != c.want || !reflect.DeepEqual(mem.Calls(), append([]toolstest.Call{}, c.called...)) || !reflect.DeepEqual(recorded, c.recorded) {
				t.Errorf("Call(%s, %s) = %+v, %v, called %+v and recorded %+v; want %+v, nil, called %+v and recorded %+v",
					c.tool, c.arguments, got, err, mem.Calls(), recorded, c.want, c.called, c.recorded)
			}
		})
	}
}

func TestExecuteApprovedRunsTheFrozenCall(t *testing.T) {
	t.Parallel()
	gate, mem := gated()

	got, err := gate.ExecuteApproved(t.Context(), Pending{Tool: "delete_note", Arguments: json.RawMessage(`{"path":"old.md"}`)})

	wantResult := tools.Result{Content: `deleted {"path":"old.md"}`}
	want := []toolstest.Call{{Name: "delete_note", Arguments: json.RawMessage(`{"path":"old.md"}`)}}
	if err != nil || got != wantResult || !reflect.DeepEqual(mem.Calls(), want) {
		t.Errorf("ExecuteApproved(delete_note) = %+v, %v and called %+v; want %+v, nil and called %+v",
			got, err, mem.Calls(), wantResult, want)
	}
}

func TestAnApprovedCallPassesTheGateAsEveryCallDoes(t *testing.T) {
	t.Parallel()
	gate, mem := gated()

	got, err := gate.ExecuteApproved(t.Context(), Pending{Tool: "delete_note", Arguments: json.RawMessage(`{ "path": "old.md" }`)})

	want := []toolstest.Call{{Name: "delete_note", Arguments: json.RawMessage(`{"path":"old.md"}`)}}
	if err != nil || got.IsError || !reflect.DeepEqual(mem.Calls(), want) {
		t.Errorf("ExecuteApproved(delete_note) = %+v, %v and called %+v; want a result, nil and called %+v, the arguments compacted by the gate",
			got, err, mem.Calls(), want)
	}
	gone, err := gate.ExecuteApproved(t.Context(), Pending{Tool: "drop_db", Arguments: json.RawMessage(`{}`)})
	if want := tools.UnknownTool("drop_db"); err != nil || gone != want || len(mem.Calls()) != 1 {
		t.Errorf("ExecuteApproved(drop_db) = %+v, %v and called %+v; want %+v, nil and no further call", gone, err, mem.Calls(), want)
	}
}

func TestGateViewKeepsToolsContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(*testing.T) tools.Provider {
		gate, _ := gated()
		return gate.ForTurn(func(Pending) {})
	})
}
