package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"

	inboxv1 "github.com/duq-ecosystem/duq/internal/gen/duq/inbox/v1"
	"github.com/duq-ecosystem/duq/test/doubles/telegram"
)

// row is one row of the table events.
type row struct {
	Seq    int64
	Turn   *int64
	Type   string
	Origin *string
	Data   json.RawMessage
}

// events returns the rows of the table events of the world's core, by ascending seq.
func (w *world) events() []row {
	w.t.Helper()
	conn, err := pgx.Connect(w.t.Context(), envValue(w.t, w.coreEnv, "DUQ_POSTGRES_DSN"))
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(context.Background()); err != nil {
			w.t.Error(err)
		}
	}()
	rows, err := conn.Query(w.t.Context(), `SELECT seq, turn, type, origin, data FROM events ORDER BY seq`)
	if err != nil {
		w.t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		w.t.Fatal(err)
	}
	return all
}

// turnEvents returns the rows of the world's journal that belong to turns, by ascending seq.
func (w *world) turnEvents() []row {
	w.t.Helper()
	var out []row
	for _, r := range w.events() {
		if r.Type != "owner.greeted" {
			out = append(out, r)
		}
	}
	return out
}

func types(rows []row) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Type)
	}
	return out
}

// field returns the value of key in the data of r, decoded.
func field(t *testing.T, r row, key string) any {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal(r.Data, &data); err != nil {
		t.Fatal(err)
	}
	return data[key]
}

// assertJSON checks that got and want are equal JSON values.
func assertJSON(t *testing.T, name string, got any, want string) {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, w) {
		t.Errorf("%s is %v, want %s", name, got, want)
	}
}

// publish publishes an input to the inbox subject as a bus client.
func publish(t *testing.T, data []byte) {
	t.Helper()
	nc := connectBus(t)
	msg := nats.NewMsg("duq.inbox")
	msg.Header.Set("Duq-Request-Id", "test")
	msg.Data = data
	if err := nc.PublishMsg(msg); err != nil {
		t.Fatal(err)
	}
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}
}

func TestAnsweredTurnIsRecorded(t *testing.T) {
	w := running(t)
	w.send("hello")
	w.expect("echo: hello")
	w.core.waitFor("answer delivered")
	rows := w.turnEvents()
	want := []string{"input.received", "turn.started", "model.replied", "turn.finished", "answer.delivered"}
	if !slices.Equal(types(rows), want) {
		t.Fatalf("event types %q, want %q", types(rows), want)
	}
	if rows[0].Turn != nil {
		t.Errorf("input.received has turn %d, want null", *rows[0].Turn)
	}
	for _, r := range rows[1:] {
		if r.Turn == nil || *r.Turn != rows[0].Seq {
			t.Errorf("%s has turn %v, want %d", r.Type, r.Turn, rows[0].Seq)
		}
	}
	if cause := field(t, rows[3], "error"); cause != nil {
		t.Errorf("turn.finished holds the error %v", cause)
	}
}

func TestFailedTurnIsRecorded(t *testing.T) {
	w := running(t)
	w.send("!fail")
	w.expectFailure()
	w.core.waitFor("answer delivered")
	rows := w.turnEvents()
	want := []string{"input.received", "turn.started", "turn.finished", "answer.delivered"}
	if !slices.Equal(types(rows), want) {
		t.Fatalf("event types %q, want %q", types(rows), want)
	}
	if cause, ok := field(t, rows[2], "error").(string); !ok || cause == "" {
		t.Errorf("turn.finished holds no error: %s", rows[2].Data)
	}
}

func TestEventsHoldTheMessagesOfATurn(t *testing.T) {
	w := running(t)
	update := telegram.Text(ownerID, ownerID, "private", "hello")
	w.tg.Add(update)
	w.expect("echo: hello")
	w.core.waitFor("answer delivered")
	rows := w.turnEvents()
	if len(rows) != 5 {
		t.Fatalf("event types %q, want five events", types(rows))
	}
	input, replied := rows[0], rows[2]
	if want := "telegram:" + strconv.Itoa(update.UpdateID); input.Origin == nil || *input.Origin != want {
		t.Errorf("input.received origin %v, want %s", input.Origin, want)
	}
	assertJSON(t, "the channel", field(t, input, "channel"), `"telegram"`)
	assertJSON(t, "the address", field(t, input, "address"), `"`+strconv.Itoa(ownerID)+`"`)
	assertJSON(t, "the user message", field(t, input, "message"), `{"role":"user","parts":[{"type":"text","content":"hello"}]}`)
	assertJSON(t, "the model message", field(t, replied, "message"),
		`{"role":"assistant","parts":[{"type":"reasoning","content":"thinking: hello"},{"type":"text","content":"echo: hello"}]}`)
	assertJSON(t, "the usage", field(t, replied, "usage"), `{"input_tokens":100,"output_tokens":10}`)
	if session, ok := field(t, replied, "session").(string); !ok || session == "" {
		t.Errorf("model.replied holds no session: %s", replied.Data)
	}
}

func TestInputPublishedTwiceIsRecordedOnce(t *testing.T) {
	w := running(t)
	input := marshal(t, &inboxv1.Input{Origin: "test:1", Channel: "telegram", Address: strconv.Itoa(ownerID), Text: "hello"})
	publish(t, input)
	publish(t, input)
	w.expect("echo: hello")
	// Inputs are handled in the order they were published, so the answer to a second hello would come before this.
	w.send("sentinel")
	w.expect("echo: sentinel")
	var recorded int
	for _, r := range w.events() {
		if r.Origin != nil && *r.Origin == "test:1" {
			recorded++
		}
	}
	if recorded != 1 {
		t.Errorf("%d events have the origin test:1, want 1", recorded)
	}
}

func TestUndecodableInputIsDropped(t *testing.T) {
	w := running(t)
	publish(t, []byte{0xFF, 0xFF})
	w.send("hello")
	if line := w.core.waitFor("input dropped"); line["level"] != "ERROR" {
		t.Errorf("input dropped line has the level %v, want ERROR", line["level"])
	}
	w.expect("echo: hello")
}

func TestInputForAnUnknownChannelIsDropped(t *testing.T) {
	w := running(t)
	publish(t, marshal(t, &inboxv1.Input{Origin: "test:2", Channel: "nothing", Address: "1", Text: "hello"}))
	w.send("hello")
	w.expect("echo: hello")
	for _, r := range w.events() {
		if r.Origin != nil && *r.Origin == "test:2" {
			t.Errorf("an event has the origin test:2: %s", r.Type)
		}
	}
}

func TestModelIsToldTheSystemText(t *testing.T) {
	system, err := os.ReadFile(filepath.Join(repoRoot, "internal", "agent", "system.md"))
	if err != nil {
		t.Fatal(err)
	}
	w := running(t)
	w.send("!system")
	w.expect("echo: " + string(system))
}

func TestModelIsOfferedNoTools(t *testing.T) {
	w := running(t)
	w.send("!tools")
	w.expect("echo: none")
}
