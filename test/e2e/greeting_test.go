package e2e

import (
	"net/http"
	"testing"
)

// greeting is what the core sends its owner through a channel at its first start.
const greeting = "Duq is installed and ready. Write to me here."

// greetings returns the owner.greeted rows of the world's journal.
func (w *world) greetings() []row {
	w.t.Helper()
	var out []row
	for _, r := range w.events() {
		if r.Type == "owner.greeted" {
			out = append(out, r)
		}
	}
	return out
}

func TestDuqGreetsItsOwnerAtTheFirstStart(t *testing.T) {
	w := newWorld(t)
	w.startCore()
	w.expect(greeting)
	rows := w.greetings()
	if len(rows) != 1 {
		t.Fatalf("the journal holds %d owner.greeted, want 1", len(rows))
	}
	var data any = map[string]any{"channel": field(t, rows[0], "channel")}
	assertJSON(t, "the data of owner.greeted", data, `{"channel": "telegram"}`)
	if rows[0].Turn != nil {
		t.Errorf("owner.greeted has the turn %d, want none", *rows[0].Turn)
	}
}

func TestDuqGreetsItsOwnerOnce(t *testing.T) {
	w := running(t)
	w.core.stop()
	w.startCore()
	// Messages go out in order, so a second greeting would come before this answer.
	w.send("sentinel")
	w.expect("echo: sentinel")
}

func TestUndeliveredGreetingIsSentAtTheNextStart(t *testing.T) {
	w := newWorld(t)
	w.tg.FailNextSend(http.StatusBadGateway)
	w.core = start(t, binary(t, "duq"), w.coreEnv)
	w.core.waitFor("send failed")
	w.core.waitFor("listening")
	w.core.stop()
	w.startCore()
	w.expect(greeting)
	w.send("sentinel")
	w.expect("echo: sentinel")
}
