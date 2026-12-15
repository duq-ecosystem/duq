package e2e

import (
	"net/http"
	"strings"
	"testing"

	"github.com/nats-io/nats.go"
	"google.golang.org/protobuf/proto"

	"github.com/duq-ecosystem/duq/internal/bus"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/test/doubles/telegram"
)

func TestThoughtAndTextArePublished(t *testing.T) {
	deltas := make(chan *nats.Msg, 100)
	nc := connectBus(t)
	if _, err := nc.ChanSubscribe("duq.turn.*.delta", deltas); err != nil {
		t.Fatal(err)
	}
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}
	w := running(t)
	w.send("hello")
	w.expect("echo: hello")

	var got []*nodev1.TurnDelta
	for len(deltas) > 0 {
		var delta nodev1.TurnDelta
		if err := proto.Unmarshal((<-deltas).Data, &delta); err != nil {
			t.Fatal(err)
		}
		got = append(got, &delta)
	}
	if len(got) < 2 || got[0].GetKind() != nodev1.TurnDelta_KIND_THOUGHT || got[0].GetText() != "thinking: hello" {
		t.Fatalf("deltas %v do not start with the thought %q", got, "thinking: hello")
	}
	var text strings.Builder
	for _, delta := range got[1:] {
		if delta.GetKind() != nodev1.TurnDelta_KIND_TEXT {
			t.Fatalf("delta %v after the thought is not text", delta)
		}
		text.WriteString(delta.GetText())
	}
	if text.String() != "echo: hello" {
		t.Errorf("text deltas concatenate to %q, want %q", text.String(), "echo: hello")
	}
}

func TestOwnerTextGetsAnAnswer(t *testing.T) {
	w := running(t)
	w.send("hello")
	w.expect("echo: hello")
}

func TestRedeliveredUpdateIsAnsweredOnce(t *testing.T) {
	w := running(t)
	w.tg.AddTwice(telegram.Text(ownerID, ownerID, "private", "hello"))
	w.expect("echo: hello")
	// Answers of a chat go out in the order of its updates, so a second answer to hello would come before this one.
	w.send("sentinel")
	w.expect("echo: sentinel")
}

func TestUpdateReceivedBeforeAStopIsAnsweredAfterTheStart(t *testing.T) {
	w := newWorld(t)
	w.startCore()
	w.send("hello")
	w.core.waitFor("turn stored")
	w.core.stop()
	w.startCore()
	w.startNode()
	w.expect("echo: hello")
	w.send("sentinel")
	w.expect("echo: sentinel")
}

func TestTurnCommandedBeforeAStopIsAnsweredAfterTheStart(t *testing.T) {
	w := newWorld(t)
	commands := make(chan *nats.Msg, 1)
	nc := connectBus(t)
	if _, err := nc.ChanSubscribe(bus.NodeTurnSubject(engineNode), commands); err != nil {
		t.Fatal(err)
	}
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}
	w.startCore()
	w.send("hello")
	<-commands
	w.core.stop()
	nc.Close()
	w.startCore()
	w.startNode()
	w.expect("echo: hello")
	w.send("sentinel")
	w.expect("echo: sentinel")
}

func TestMessageOfAStrangerIsIgnored(t *testing.T) {
	w := running(t)
	w.tg.Add(telegram.Text(ownerID+1, ownerID+1, "private", "hello"))
	w.send("second")
	w.expect("echo: second")
}

func TestOwnerMessageInAGroupIsIgnored(t *testing.T) {
	w := running(t)
	w.tg.Add(telegram.Text(ownerID, -100, "group", "hello"))
	w.send("second")
	w.expect("echo: second")
}

func TestOwnerPhotoGetsTheFixedReply(t *testing.T) {
	w := running(t)
	w.tg.Add(telegram.Photo(ownerID))
	w.expect("Only text messages are supported.")
	w.send("sentinel")
	w.expect("echo: sentinel")
}

func TestPollingContinuesAfterAServerError(t *testing.T) {
	w := newWorld(t)
	w.tg.FailNext(http.StatusBadGateway)
	w.startCore()
	w.startNode()
	w.send("hello")
	w.expect("echo: hello")
}

func TestMessageSentWithoutANodeIsAnsweredWhenTheNodeStarts(t *testing.T) {
	w := newWorld(t)
	w.startCore()
	w.send("hello")
	w.core.waitFor("turn stored")
	w.startNode()
	w.expect("echo: hello")
	w.send("sentinel")
	w.expect("echo: sentinel")
}
