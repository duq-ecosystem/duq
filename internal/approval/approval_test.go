package approval_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

type spyRecorder struct {
	recorded []approval.Pending
	err      error
}

func (r *spyRecorder) Record(_ context.Context, p approval.Pending) error {
	if r.err != nil {
		return r.err
	}
	r.recorded = append(r.recorded, p)
	return nil
}

// gated returns the tools in memory, read_note free, delete_note with consequences and connect with consequences and
// a card, and their view through the gate for a turn whose approvals rec records, each named 1-1.
func gated(rec *spyRecorder) (tools.Provider, *toolstest.Memory) {
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "read_note", Description: "Read a note"},
		func(_ context.Context, args json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "read " + string(args)}, nil
		})
	mem.Add(tools.Tool{Name: "delete_note", Description: "Delete a note", Consequences: true},
		func(_ context.Context, args json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "deleted " + string(args)}, nil
		})
	mem.Add(tools.Tool{
		Name: "connect", Description: "Connect a server", Consequences: true,
		Card: func(_ context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
			if string(arguments) == `{"server":"unknown"}` {
				return "", nil, "unknown is not known", nil
			}
			return "Connect Notes", json.RawMessage(`{"server":"notes","connector":"resolved"}`), "", nil
		},
	}, nil)
	return approval.NewGate(mem).ForTurn(rec, func() string { return "1-1" }), mem
}

func TestToolWithoutConsequencesRunsFreely(t *testing.T) {
	t.Parallel()
	rec := &spyRecorder{}
	view, mem := gated(rec)

	res, err := view.Call(t.Context(), "read_note", json.RawMessage(`{"path":"daily.md"}`))
	if err != nil {
		t.Fatalf("Call returned error %v", err)
	}
	if want := (tools.Result{Content: `read {"path":"daily.md"}`}); res != want {
		t.Errorf("Call returned %+v, want %+v", res, want)
	}
	want := []toolstest.Call{{Name: "read_note", Arguments: json.RawMessage(`{"path":"daily.md"}`)}}
	if calls := mem.Calls(); !reflect.DeepEqual(calls, want) {
		t.Errorf("underlying Calls = %+v, want %+v", calls, want)
	}
	if len(rec.recorded) != 0 {
		t.Errorf("recorded %+v, want no approval requests", rec.recorded)
	}
}

func TestToolWithConsequencesNeverBypassesGate(t *testing.T) {
	t.Parallel()
	rec := &spyRecorder{}
	view, mem := gated(rec)

	res, err := view.Call(t.Context(), "delete_note", json.RawMessage(`{"path":"secret.md"}`))
	if err != nil {
		t.Fatalf("Call returned error %v", err)
	}
	if res.IsError || !strings.Contains(res.Content, "Confirmation requested") || !strings.Contains(res.Content, "has not run") {
		t.Errorf("Call returned %+v, want a confirmation requested and a not run notice without IsError", res)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("underlying Calls = %+v, want zero calls", calls)
	}
	want := []approval.Pending{{ID: "1-1", Tool: "delete_note", Description: "Delete a note",
		Arguments: json.RawMessage(`{"path":"secret.md"}`)}}
	if !reflect.DeepEqual(rec.recorded, want) {
		t.Errorf("recorded %+v, want %+v", rec.recorded, want)
	}
}

func TestTheCardOfAToolIsWhatTheOwnerApproves(t *testing.T) {
	t.Parallel()
	rec := &spyRecorder{}
	view, _ := gated(rec)

	refused, refusedErr := view.Call(t.Context(), "connect", json.RawMessage(`{"server":"unknown"}`))
	asked, askedErr := view.Call(t.Context(), "connect", json.RawMessage(`{"server":"notes"}`))

	if want := (tools.Result{Content: "unknown is not known", IsError: true}); refusedErr != nil || refused != want {
		t.Errorf("Call of the unknown server returned %+v, %v; want %+v, nil", refused, refusedErr, want)
	}
	if askedErr != nil || asked.IsError {
		t.Errorf("Call of a known server returned %+v, %v; want a confirmation requested", asked, askedErr)
	}
	want := []approval.Pending{{ID: "1-1", Tool: "connect", Description: "Connect Notes",
		Arguments: json.RawMessage(`{"server":"notes","connector":"resolved"}`)}}
	if !reflect.DeepEqual(rec.recorded, want) {
		t.Errorf("recorded %+v, want %+v", rec.recorded, want)
	}
}

func TestUnknownToolIsRefusedWithoutCallingProvider(t *testing.T) {
	t.Parallel()
	rec := &spyRecorder{}
	view, mem := gated(rec)

	res, err := view.Call(t.Context(), "drop_db", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Call returned error %v", err)
	}
	if !res.IsError || !strings.Contains(res.Content, "drop_db") {
		t.Errorf("Call returned %+v, want IsError=true naming drop_db", res)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("underlying Calls = %+v, want zero calls", calls)
	}
	if len(rec.recorded) != 0 {
		t.Errorf("recorded %+v, want no approval requests", rec.recorded)
	}
}

func TestArgumentsAreNormalizedAndMalformedJSONIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name      string
		tool      string
		arguments json.RawMessage
		refused   bool
		called    []toolstest.Call
		recorded  []string
	}{
		{"malformed arguments are refused", "delete_note", json.RawMessage(`{bad`), true, []toolstest.Call{}, []string{}},
		{"no arguments are an empty object", "read_note", nil, false,
			[]toolstest.Call{{Name: "read_note", Arguments: json.RawMessage(`{}`)}}, []string{}},
		{"white space is an empty object", "read_note", json.RawMessage("  \t "), false,
			[]toolstest.Call{{Name: "read_note", Arguments: json.RawMessage(`{}`)}}, []string{}},
		{"gated arguments are compacted", "delete_note", json.RawMessage("{\n  \"path\": \"a.md\"\n}"), false,
			[]toolstest.Call{}, []string{`{"path":"a.md"}`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rec := &spyRecorder{}
			view, mem := gated(rec)

			res, err := view.Call(t.Context(), c.tool, c.arguments)
			if err != nil {
				t.Fatalf("Call returned error %v", err)
			}
			if res.IsError != c.refused || (c.refused && !strings.Contains(res.Content, c.tool)) {
				t.Errorf("Call returned %+v, want IsError=%v naming %s when refused", res, c.refused, c.tool)
			}
			if calls := mem.Calls(); !reflect.DeepEqual(calls, c.called) {
				t.Errorf("underlying Calls = %+v, want %+v", calls, c.called)
			}
			recorded := make([]string, 0, len(rec.recorded))
			for _, p := range rec.recorded {
				recorded = append(recorded, string(p.Arguments))
			}
			if !reflect.DeepEqual(recorded, c.recorded) {
				t.Errorf("recorded the arguments %q, want %q", recorded, c.recorded)
			}
		})
	}
}

func TestExecuteApprovedRunsTheFrozenCall(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "delete_note", Description: "Delete a note", Consequences: true},
		func(_ context.Context, args json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "deleted " + string(args)}, nil
		})

	res, err := approval.NewGate(mem).ExecuteApproved(t.Context(), approval.Pending{
		ID: "1-1", Tool: "delete_note", Description: "Delete a note", Arguments: json.RawMessage(`{"path":"old.md"}`),
	})
	if err != nil {
		t.Fatalf("ExecuteApproved returned error %v", err)
	}
	if want := (tools.Result{Content: `deleted {"path":"old.md"}`}); res != want {
		t.Errorf("ExecuteApproved returned %+v, want %+v", res, want)
	}
	want := []toolstest.Call{{Name: "delete_note", Arguments: json.RawMessage(`{"path":"old.md"}`)}}
	if calls := mem.Calls(); !reflect.DeepEqual(calls, want) {
		t.Errorf("underlying Calls = %+v, want %+v", calls, want)
	}
}

func TestRecorderFailureNeverCallsProvider(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("record failed")
	view, mem := gated(&spyRecorder{err: sentinel})

	if _, err := view.Call(t.Context(), "delete_note", json.RawMessage(`{}`)); !errors.Is(err, sentinel) {
		t.Errorf("Call returned %v, want %v", err, sentinel)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("underlying Calls = %+v, want zero calls", calls)
	}
}

func TestGateViewKeepsToolsContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(*testing.T) tools.Provider {
		view, _ := gated(&spyRecorder{})
		return view
	})
}
