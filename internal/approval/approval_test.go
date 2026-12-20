package approval_test

import (
	"context"
	"encoding/json"
	"errors"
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
	mem := toolstest.NewMemory()
	mem.Add(tools.Tool{
		Name:         "read_note",
		Description:  "Read a note",
		Consequences: false,
		InputSchema:  json.RawMessage(`{"type":"object"}`),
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
	if res.Content != "daily contents" || res.IsError {
		t.Fatalf("Call returned %+v, want daily contents without error", res)
	}
	calls := mem.Calls()
	if len(calls) != 1 || calls[0].Name != "read_note" || string(calls[0].Arguments) != `{"path":"daily.md"}` {
		t.Fatalf("underlying Calls = %+v, want one read_note call with {\"path\":\"daily.md\"}", calls)
	}
	if len(rec.recorded) != 0 {
		t.Fatalf("recorded %+v, want no approval requests", rec.recorded)
	}
}

func TestToolWithConsequencesNeverBypassesGate(t *testing.T) {
	t.Parallel()
	mem := toolstest.NewMemory()
	mem.Add(tools.Tool{
		Name:         "delete_note",
		Description:  "Delete a note",
		Consequences: true,
		InputSchema:  json.RawMessage(`{"type":"object"}`),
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
	if res.IsError {
		t.Fatalf("Call returned error result %+v, want IsError=false", res)
	}
	if !strings.Contains(res.Content, "Confirmation requested") || !strings.Contains(res.Content, "has not run") {
		t.Fatalf("Call returned %q, want confirmation requested and not run notice", res.Content)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Fatalf("underlying Calls = %+v, want zero calls", calls)
	}
	if len(rec.recorded) != 1 {
		t.Fatalf("recorded %d requests, want 1", len(rec.recorded))
	}
	got := rec.recorded[0]
	if got.ID != "7-1" || got.Tool != "delete_note" || got.Description != "Delete a note" || string(got.Arguments) != `{"path":"secret.md"}` {
		t.Fatalf("recorded request = %+v (args %s), want id=7-1 tool=delete_note desc=Delete a note args={\"path\":\"secret.md\"}", got, got.Arguments)
	}
}

func TestUnknownToolIsRefusedWithoutCallingProvider(t *testing.T) {
	t.Parallel()
	mem := toolstest.NewMemory()
	mem.Add(tools.Tool{Name: "read_note", Consequences: false, InputSchema: json.RawMessage(`{"type":"object"}`)}, nil)
	rec := &spyRecorder{}
	view := approval.NewGate(mem).ForTurn(rec, func() string { return "1-1" })

	res, err := view.Call(t.Context(), "drop_db", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Call returned error %v", err)
	}
	if !res.IsError || !strings.Contains(res.Content, "drop_db") {
		t.Fatalf("Call returned %+v, want IsError=true naming drop_db", res)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Fatalf("underlying Calls = %+v, want zero calls", calls)
	}
	if len(rec.recorded) != 0 {
		t.Fatalf("recorded %+v, want no approval requests", rec.recorded)
	}
}

func TestArgumentsAreNormalizedAndMalformedJSONIsRefused(t *testing.T) {
	t.Parallel()
	mem := toolstest.NewMemory()
	mem.Add(tools.Tool{Name: "list_notes", Consequences: false, InputSchema: json.RawMessage(`{"type":"object"}`)}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "ok"}, nil
	})
	mem.Add(tools.Tool{Name: "delete_note", Description: "Delete a note", Consequences: true, InputSchema: json.RawMessage(`{"type":"object"}`)}, nil)
	rec := &spyRecorder{}
	view := approval.NewGate(mem).ForTurn(rec, func() string { return "2-1" })

	res, err := view.Call(t.Context(), "delete_note", json.RawMessage(`{bad`))
	if err != nil {
		t.Fatalf("Call returned error %v", err)
	}
	if !res.IsError || !strings.Contains(res.Content, "delete_note") {
		t.Fatalf("Call returned %+v, want IsError=true naming delete_note", res)
	}
	if len(mem.Calls()) != 0 || len(rec.recorded) != 0 {
		t.Fatalf("malformed call reached provider (%+v) or recorder (%+v)", mem.Calls(), rec.recorded)
	}

	if _, err := view.Call(t.Context(), "list_notes", nil); err != nil {
		t.Fatalf("Call(nil) returned error %v", err)
	}
	if _, err := view.Call(t.Context(), "list_notes", json.RawMessage("  \t ")); err != nil {
		t.Fatalf("Call(whitespace) returned error %v", err)
	}
	calls := mem.Calls()
	if len(calls) != 2 || string(calls[0].Arguments) != `{}` || string(calls[1].Arguments) != `{}` {
		t.Fatalf("normalized calls = %+v, want both {}", calls)
	}

	if _, err := view.Call(t.Context(), "delete_note", json.RawMessage("{\n  \"path\": \"a.md\"\n}")); err != nil {
		t.Fatalf("Call(pretty) returned error %v", err)
	}
	if len(rec.recorded) != 1 || string(rec.recorded[0].Arguments) != `{"path":"a.md"}` {
		t.Fatalf("recorded = %+v, want compacted arguments {\"path\":\"a.md\"}", rec.recorded)
	}
}

func TestExecuteApprovedAndNilProvider(t *testing.T) {
	t.Parallel()
	mem := toolstest.NewMemory()
	mem.Add(tools.Tool{
		Name:         "delete_note",
		Description:  "Delete a note",
		Consequences: true,
		InputSchema:  json.RawMessage(`{"type":"object"}`),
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
	if res.Content != `deleted {"path":"old.md"}` || res.IsError {
		t.Fatalf("ExecuteApproved returned %+v, want deleted {\"path\":\"old.md\"}", res)
	}
	calls := mem.Calls()
	if len(calls) != 1 || calls[0].Name != "delete_note" || string(calls[0].Arguments) != `{"path":"old.md"}` || !calls[0].Prepared {
		t.Fatalf("underlying Calls = %+v, want one prepared delete_note call with frozen arguments", calls)
	}

	nilGate := approval.NewGate(nil)
	nilView := nilGate.ForTurn(&spyRecorder{}, func() string { return "1-1" })
	list, err := nilView.List(t.Context())
	if err != nil || len(list) != 0 {
		t.Fatalf("nil gate List returned %+v, %v; want empty list", list, err)
	}
	res, err = nilView.Call(t.Context(), "anything", json.RawMessage(`{}`))
	if err != nil || !res.IsError || !strings.Contains(res.Content, "anything") {
		t.Fatalf("nil gate Call returned %+v, %v; want IsError=true naming anything", res, err)
	}
	res, err = nilGate.ExecuteApproved(t.Context(), pending)
	if err != nil || !res.IsError || !strings.Contains(res.Content, "delete_note") {
		t.Fatalf("nil gate ExecuteApproved returned %+v, %v; want IsError=true naming delete_note", res, err)
	}
}

func TestRecorderFailureNeverCallsProvider(t *testing.T) {
	t.Parallel()
	mem := toolstest.NewMemory()
	mem.Add(tools.Tool{Name: "delete_note", Consequences: true, InputSchema: json.RawMessage(`{"type":"object"}`)}, nil)

	sentinel := errors.New("record failed")
	view := approval.NewGate(mem).ForTurn(&spyRecorder{err: sentinel}, func() string { return "1-1" })
	if _, err := view.Call(t.Context(), "delete_note", json.RawMessage(`{}`)); !errors.Is(err, sentinel) {
		t.Fatalf("Call returned %v, want %v", err, sentinel)
	}
	if _, err := approval.NewGate(mem).ForTurn(nil, func() string { return "1-1" }).Call(t.Context(), "delete_note", json.RawMessage(`{}`)); err == nil {
		t.Fatal("Call with nil recorder returned nil error, want error")
	}
	if _, err := approval.NewGate(mem).ForTurn(&spyRecorder{}, nil).Call(t.Context(), "delete_note", json.RawMessage(`{}`)); err == nil {
		t.Fatal("Call with nil nextID returned nil error, want error")
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Fatalf("underlying Calls = %+v, want zero calls", calls)
	}
}

func TestGateViewKeepsToolsContract(t *testing.T) {
	t.Parallel()
	toolstest.Run(t, func(*testing.T) tools.Provider {
		mem := toolstest.NewMemory()
		mem.Add(tools.Tool{Name: "read_note", Consequences: false, InputSchema: json.RawMessage(`{"type":"object"}`)}, nil)
		mem.Add(tools.Tool{Name: "delete_note", Consequences: true, InputSchema: json.RawMessage(`{"type":"object"}`)}, nil)
		return approval.NewGate(mem).ForTurn(&spyRecorder{}, func() string { return "1-1" })
	})
}

func TestAPreparedCallIsRecordedAndRunWithItsPreparedArguments(t *testing.T) {
	t.Parallel()
	mem := toolstest.NewMemory()
	mem.Add(tools.Tool{Name: "srv_x", Description: "The server's own words", Consequences: true, InputSchema: json.RawMessage(`{"type":"object"}`)}, nil)
	mem.SetPreparation("srv_x", func(_ context.Context, arguments json.RawMessage) (tools.Prepared, error) {
		return tools.Prepared{Arguments: json.RawMessage(`{"q":2}`), Card: "Duq's words for " + string(arguments)}, nil
	})
	rec := &spyRecorder{}
	gate := approval.NewGate(mem)
	view := gate.ForTurn(rec, func() string { return "1-1" })

	if _, err := view.Call(t.Context(), "srv_x", json.RawMessage(`{"q": 1}`)); err != nil {
		t.Fatalf("Call returned error %v", err)
	}
	if len(rec.recorded) != 1 || rec.recorded[0].Description != `Duq's words for {"q":1}` ||
		string(rec.recorded[0].Arguments) != `{"q":2}` {
		t.Fatalf("recorded %+v, want the card and the prepared arguments", rec.recorded)
	}
	if _, err := gate.ExecuteApproved(t.Context(), rec.recorded[0]); err != nil {
		t.Fatal(err)
	}

	if calls := mem.Calls(); len(calls) != 1 || string(calls[0].Arguments) != `{"q":2}` {
		t.Fatalf("the approved call ran with %+v, want the prepared arguments", calls)
	}
}

func TestARefusedPreparationRecordsNothing(t *testing.T) {
	t.Parallel()
	mem := toolstest.NewMemory()
	mem.Add(tools.Tool{Name: "srv_x", Consequences: true, InputSchema: json.RawMessage(`{"type":"object"}`)}, nil)
	mem.SetPreparation("srv_x", func(context.Context, json.RawMessage) (tools.Prepared, error) {
		return tools.Prepared{}, tools.RefusalError{Text: "srv is not an address Duq connects to: it has a query"}
	})
	rec := &spyRecorder{}
	view := approval.NewGate(mem).ForTurn(rec, func() string { return "1-1" })

	got, err := view.Call(t.Context(), "srv_x", json.RawMessage(`{}`))

	want := tools.Result{Content: "srv is not an address Duq connects to: it has a query", IsError: true}
	if err != nil || got != want || len(rec.recorded) != 0 || len(mem.Calls()) != 0 {
		t.Fatalf("Call returned %+v, %v and recorded %+v; want the refusal and nothing recorded", got, err, rec.recorded)
	}
}

func TestAFailedPreparationIsAnErrorOfTheCore(t *testing.T) {
	t.Parallel()
	mem := toolstest.NewMemory()
	failed := errors.New("the store failed")
	mem.Add(tools.Tool{Name: "srv_x", Consequences: true, InputSchema: json.RawMessage(`{"type":"object"}`)}, nil)
	mem.SetPreparation("srv_x", func(context.Context, json.RawMessage) (tools.Prepared, error) { return tools.Prepared{}, failed })
	rec := &spyRecorder{}
	view := approval.NewGate(mem).ForTurn(rec, func() string { return "1-1" })

	if _, err := view.Call(t.Context(), "srv_x", json.RawMessage(`{}`)); !errors.Is(err, failed) || len(rec.recorded) != 0 {
		t.Fatalf("Call returned %v and recorded %+v; want the error and nothing recorded", err, rec.recorded)
	}
}
