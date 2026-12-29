package approval

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"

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
			// Pipeline: A tool without consequences runs freely through the gate.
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
			// Pipeline: A refusal of a card is told apart from its text.
			name: "the_cards_refusal_is_told", tool: "connect", arguments: `{"server":"unknown"}`,
			want: tools.Result{Content: "unknown is not known", IsError: true},
		},
		// Pipeline: An unknown tool is refused without calling the provider.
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

			got, err := tools.ProviderFunc(gate.ForTurn(func(p Pending) { recorded = append(recorded, p) }).List).Call(t.Context(), c.tool, json.RawMessage(c.arguments))

			if err != nil || !got.Equal(c.want) || !reflect.DeepEqual(mem.Calls(), append([]toolstest.Call{}, c.called...)) || !reflect.DeepEqual(recorded, c.recorded) {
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
	if err != nil || !got.Equal(wantResult) || !reflect.DeepEqual(mem.Calls(), want) {
		t.Errorf("ExecuteApproved(delete_note) = %+v, %v and called %+v; want %+v, nil and called %+v",
			got, err, mem.Calls(), wantResult, want)
	}
}

// Pipeline: An approved call passes the gate as every call does.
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
	if want := tools.UnknownTool("drop_db"); err != nil || !gone.Equal(want) || len(mem.Calls()) != 1 {
		t.Errorf("ExecuteApproved(drop_db) = %+v, %v and called %+v; want %+v, nil and no further call", gone, err, mem.Calls(), want)
	}
}

func TestGateViewKeepsToolsContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(*testing.T) tools.Provider {
		gate, _ := gated()
		return tools.ProviderFunc(gate.ForTurn(func(Pending) {}).List)
	})
}

// Pipeline: An approved call of an unread group reads only that group.
func TestGateWrapsGroupHeldAndReadToolsAndExecuteApprovedReadsOnlyTargetGroup(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	var readA, readB, ranA int
	mem.AddGroup(tools.Group{
		Name: "a",
		Read: func(context.Context) ([]tools.Tool, string, error) {
			readA++
			return []tools.Tool{{
				Name: "a_del", Description: "Delete", Consequences: true,
				Call: func(_ context.Context, args json.RawMessage) (tools.Result, error) {
					ranA++
					return tools.Result{Content: "deleted " + string(args)}, nil
				},
			}}, "", nil
		},
	})
	mem.AddGroup(tools.Group{
		Name: "b",
		Read: func(context.Context) ([]tools.Tool, string, error) {
			readB++
			return nil, "", errors.New("should not be read")
		},
	})
	mem.AddGroupTool("c", tools.Tool{Name: "c_act", Description: "Act", Consequences: true}, nil)

	gate := NewGate(mem)
	var recorded []Pending
	turn := gate.ForTurn(func(p Pending) { recorded = append(recorded, p) })
	groups, err := turn.Groups(t.Context())
	if err != nil || len(groups) != 3 {
		t.Fatalf("Groups() = %d, %v; want 3, nil", len(groups), err)
	}
	// Held tool in group c is gated.
	res, err := groups[2].Held[0].Call(t.Context(), json.RawMessage(`{"k":1}`))
	if err != nil || res.Content != confirmationRequested || len(recorded) != 1 || recorded[0].Tool != "c_act" {
		t.Fatalf("Held Call(c_act) = %+v, %v, recorded=%+v; want pending c_act", res, err, recorded)
	}
	// Read tool in group a is gated.
	aTools, refused, err := groups[0].Read(t.Context())
	if err != nil || refused != "" || len(aTools) != 1 {
		t.Fatalf("Read(a) = %d, %q, %v; want 1 tool", len(aTools), refused, err)
	}
	res, err = aTools[0].Call(t.Context(), json.RawMessage(`{"x":2}`))
	if err != nil || res.Content != confirmationRequested || ranA != 0 || len(recorded) != 2 || recorded[1].Tool != "a_del" {
		t.Fatalf("Read Call(a_del) = %+v, %v, ranA=%d, recorded=%+v; want pending a_del", res, err, ranA, recorded)
	}
	// ExecuteApproved reads only group a (not b) and executes a_del.
	got, err := gate.ExecuteApproved(t.Context(), Pending{Tool: "a_del", Arguments: json.RawMessage(`{ "x": 2 }`)})
	if err != nil || got.Content != `deleted {"x":2}` || ranA != 1 || readB != 0 {
		t.Errorf("ExecuteApproved(a_del) = %+v, %v, ranA=%d, readB=%d; want deleted, nil, 1, 0", got, err, ranA, readB)
	}
}

func TestExecuteApprovedHandlesGroupRefusalAndError(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	boom := errors.New("store broken")
	mem.AddGroup(tools.Group{
		Name: "down",
		Read: func(context.Context) ([]tools.Tool, string, error) {
			return nil, "Down did not answer: timeout", nil
		},
	})
	mem.AddGroup(tools.Group{
		Name: "err",
		Read: func(context.Context) ([]tools.Tool, string, error) {
			return nil, "", boom
		},
	})
	gate := NewGate(mem)

	res, err := gate.ExecuteApproved(t.Context(), Pending{Tool: "down_x", Arguments: json.RawMessage(`{}`)})
	if err != nil || !res.IsError || res.Content != "Down did not answer: timeout" {
		t.Errorf("ExecuteApproved(down_x) = %+v, %v; want refusal error result", res, err)
	}
	if _, err := gate.ExecuteApproved(t.Context(), Pending{Tool: "err_x", Arguments: json.RawMessage(`{}`)}); !errors.Is(err, boom) {
		t.Errorf("ExecuteApproved(err_x) err = %v; want %v", err, boom)
	}
}

type failingSource struct {
	listErr, groupsErr error
}

func (f failingSource) List(context.Context) ([]tools.Tool, error) { return nil, f.listErr }

func (f failingSource) Groups(context.Context) ([]tools.Group, error) { return nil, f.groupsErr }

func TestGatePropagatesSourceErrors(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	if _, err := NewGate(failingSource{listErr: boom}).ExecuteApproved(t.Context(), Pending{Tool: "a_x"}); !errors.Is(err, boom) {
		t.Errorf("ExecuteApproved(listErr) = %v; want %v", err, boom)
	}
	if _, err := NewGate(failingSource{groupsErr: boom}).ExecuteApproved(t.Context(), Pending{Tool: "a_x"}); !errors.Is(err, boom) {
		t.Errorf("ExecuteApproved(groupsErr) = %v; want %v", err, boom)
	}
	if _, err := NewGate(failingSource{groupsErr: boom}).ForTurn(func(Pending) {}).Groups(t.Context()); !errors.Is(err, boom) {
		t.Errorf("ForTurn.Groups(groupsErr) = %v; want %v", err, boom)
	}
}

func TestForTurnSerializesConcurrentRecordCallsAndPreservesCallIndex(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fastRecorded := make(chan struct{})
		mem := toolstest.New()
		mem.Add(tools.Tool{
			Name: "act", Description: "Act", Consequences: true,
			Card: func(_ context.Context, args json.RawMessage) (string, json.RawMessage, string, error) {
				if string(args) == `{"n":0}` {
					<-fastRecorded
				}
				return "Card " + string(args), args, "", nil
			},
		}, nil)
		gate := NewGate(mem)
		var recorded []Pending
		provider := tools.ProviderFunc(gate.ForTurn(func(p Pending) {
			recorded = append(recorded, p)
			if p.Order == 1 {
				close(fastRecorded)
			}
		}).List)

		var wg sync.WaitGroup
		for i := range 2 {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				ctx := tools.WithCallIndex(t.Context(), i)
				args := json.RawMessage(`{"n":` + strconv.Itoa(i) + `}`)
				if res, err := provider.Call(ctx, "act", args); err != nil || res.Content != confirmationRequested {
					t.Errorf("Call(%d) = %+v, %v; want confirmationRequested, nil", i, res, err)
				}
			}(i)
		}
		wg.Wait()

		wantArrival := []int{1, 0}
		gotOrders := []int{recorded[0].Order, recorded[1].Order}
		if !slices.Equal(gotOrders, wantArrival) || !recorded[0].HasOrder || !recorded[1].HasOrder {
			t.Errorf("ForTurn recorded %+v; want orders [1, 0] with HasOrder=true", recorded)
		}
	})
}
