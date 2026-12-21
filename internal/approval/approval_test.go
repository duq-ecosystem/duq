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

func TestToolWithoutConsequencesRunsFreely(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:         "read_note",
		Description:  "Read a note",
		Consequences: false,
	}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "daily contents"}, nil
	})
	rec := &spyRecorder{}
	gate := approval.NewGate(mem)
	view := gate.ForTurn(rec, func() string { return "1-1" })

	res, err := view.Call(t.Context(), "read_note", json.RawMessage(`{"path":"daily.md"}`))
	if err != nil {
		t.Fatalf("Call returned error %v", err)
	}
	if want := (tools.Result{Content: "daily contents"}); res != want {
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
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:         "delete_note",
		Description:  "Delete a note",
		Consequences: true,
	}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "deleted"}, nil
	})
	rec := &spyRecorder{}
	gate := approval.NewGate(mem)
	view := gate.ForTurn(rec, func() string { return "7-1" })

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
	want := []approval.Pending{{ID: "7-1", Tool: "delete_note", Description: "Delete a note",
		Arguments: json.RawMessage(`{"path":"secret.md"}`)}}
	if !reflect.DeepEqual(rec.recorded, want) {
		t.Errorf("recorded %+v, want %+v", rec.recorded, want)
	}
}

func TestTheCardOfAToolIsWhatTheOwnerApproves(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name: "connect", Description: "Connect a server", Consequences: true,
		Card: func(_ context.Context, arguments json.RawMessage) (string, json.RawMessage, error) {
			if string(arguments) == `{"server":"unknown"}` {
				return "unknown is not known", nil, nil
			}
			return "Connect Notes", json.RawMessage(`{"server":"notes","connector":"resolved"}`), nil
		},
	}, nil)
	rec := &spyRecorder{}
	view := approval.NewGate(mem).ForTurn(rec, func() string { return "1-1" })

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
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "read_note", Consequences: false}, nil)
	rec := &spyRecorder{}
	view := approval.NewGate(mem).ForTurn(rec, func() string { return "1-1" })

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
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "list_notes", Consequences: false}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "ok"}, nil
	})
	mem.Add(tools.Tool{Name: "delete_note", Description: "Delete a note", Consequences: true}, nil)
	rec := &spyRecorder{}
	view := approval.NewGate(mem).ForTurn(rec, func() string { return "2-1" })

	res, err := view.Call(t.Context(), "delete_note", json.RawMessage(`{bad`))
	if err != nil {
		t.Fatalf("Call returned error %v", err)
	}
	if !res.IsError || !strings.Contains(res.Content, "delete_note") {
		t.Errorf("Call returned %+v, want IsError=true naming delete_note", res)
	}
	if len(mem.Calls()) != 0 || len(rec.recorded) != 0 {
		t.Errorf("malformed call reached provider (%+v) or recorder (%+v)", mem.Calls(), rec.recorded)
	}

	if _, err := view.Call(t.Context(), "list_notes", nil); err != nil {
		t.Fatalf("Call(nil) returned error %v", err)
	}
	if _, err := view.Call(t.Context(), "list_notes", json.RawMessage("  \t ")); err != nil {
		t.Fatalf("Call(whitespace) returned error %v", err)
	}
	want := []toolstest.Call{{Name: "list_notes", Arguments: json.RawMessage(`{}`)}, {Name: "list_notes", Arguments: json.RawMessage(`{}`)}}
	if calls := mem.Calls(); !reflect.DeepEqual(calls, want) {
		t.Errorf("underlying Calls = %+v, want %+v", calls, want)
	}

	if _, err := view.Call(t.Context(), "delete_note", json.RawMessage("{\n  \"path\": \"a.md\"\n}")); err != nil {
		t.Fatalf("Call(pretty) returned error %v", err)
	}
	if len(rec.recorded) != 1 || string(rec.recorded[0].Arguments) != `{"path":"a.md"}` {
		t.Errorf("recorded %+v, want compacted arguments {\"path\":\"a.md\"}", rec.recorded)
	}
}

func TestExecuteApprovedRunsTheFrozenCall(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:         "delete_note",
		Description:  "Delete a note",
		Consequences: true,
	}, func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "deleted " + string(args)}, nil
	})
	gate := approval.NewGate(mem)
	pending := approval.Pending{
		ID:          "1-1",
		Tool:        "delete_note",
		Description: "Delete a note",
		Arguments:   json.RawMessage(`{"path":"old.md"}`),
	}
	res, err := gate.ExecuteApproved(t.Context(), pending)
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
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "delete_note", Consequences: true}, nil)

	sentinel := errors.New("record failed")
	view := approval.NewGate(mem).ForTurn(&spyRecorder{err: sentinel}, func() string { return "1-1" })
	if _, err := view.Call(t.Context(), "delete_note", json.RawMessage(`{}`)); !errors.Is(err, sentinel) {
		t.Errorf("Call returned %v, want %v", err, sentinel)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("underlying Calls = %+v, want zero calls", calls)
	}
}

func TestForTurnRequiresRecorderAndID(t *testing.T) {
	t.Parallel()
	gate := approval.NewGate(toolstest.New())
	for name, forTurn := range map[string]func(){
		"NilRecorder": func() { gate.ForTurn(nil, func() string { return "1-1" }) },
		"NilNextID":   func() { gate.ForTurn(&spyRecorder{}, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Error("ForTurn() returned, want a panic")
				}
			}()
			forTurn()
		})
	}
}

func TestGateViewKeepsToolsContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(*testing.T) tools.Provider {
		mem := toolstest.New()
		mem.Add(tools.Tool{Name: "read_note", Consequences: false}, nil)
		mem.Add(tools.Tool{Name: "delete_note", Consequences: true}, nil)
		return approval.NewGate(mem).ForTurn(&spyRecorder{}, func() string { return "1-1" })
	})
}
