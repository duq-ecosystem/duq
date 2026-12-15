package e2e

import (
	"net/http"
	"testing"

	"github.com/duq-ecosystem/duq/test/doubles/telegram"
)

func TestOwnerTextGetsAnAnswer(t *testing.T) {
	w := running(t)
	w.send("hello")
	w.expect("echo: hello")
}

func TestRedeliveredUpdateIsAnsweredOnce(t *testing.T) {
	w := running(t)
	w.tg.AddTwice(telegram.Text(ownerID, ownerID, "private", "hello"))
	w.expect("echo: hello")
	// Answers go out in the order of the inputs, so a second answer to hello would come before this one.
	w.send("sentinel")
	w.expect("echo: sentinel")
}

func TestUpdateReceivedBeforeAStopIsAnsweredAfterTheStart(t *testing.T) {
	w := running(t)
	held := w.hold("a")
	w.send("!hold a")
	held()
	w.send("hello")
	w.core.waitFor("input received")
	w.core.waitFor("input received")
	w.core.stop()
	w.startCore()
	w.expect("Turn failed: the core restarted.", "echo: hello")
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
	w.expect(greeting)
	w.send("hello")
	w.expect("echo: hello")
}

func TestUnsentAnswerIsSentBeforeTheNextTurn(t *testing.T) {
	w := running(t)
	w.tg.FailNextSend(http.StatusBadGateway)
	w.send("one")
	w.core.waitFor("send failed")
	w.send("two")
	w.expect("echo: one", "echo: two")
}
