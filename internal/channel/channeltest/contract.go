package channeltest

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Platform is the platform's side of a channel under the contract: what the suite asks of whoever opens the channel,
// to see from outside it what the port promises.
type Platform interface {
	// Deliver delivers arrival to the running Receive under an identifier it chooses, and returns the arrival as the
	// channel is to hand it over.
	Deliver(arrival channel.Inbound) channel.Inbound
	// FailPoll makes the next poll fail once so the following successful poll signals recovery.
	FailPoll()
	// Refuse makes the platform refuse every later send for good with text.
	Refuse(text string)
	// Lose makes every later send not arrive.
	Lose()
	// Posted is the number of messages the platform took.
	Posted() int
	// Buttons returns the labels of the buttons under the message the platform took as the one numbered message, from
	// zero; none for a message without buttons.
	Buttons(message int) []string
	// TwoMessages returns a text the platform shows as two messages.
	TwoMessages() string
	// Offered returns the commands the platform offers people, in order; none for a platform that offers none.
	Offered() []channel.Command
}

// The person who writes in the cases of the contract, and where an answer to them goes.
const (
	sender  = "7"
	address = "42"
)

// scenario is one case of the contract, run on a channel opened for it with the platform's side of it.
type scenario struct {
	name string
	run  func(tb testing.TB, c channel.Channel, p Platform)
}

// Contract runs the contract of the port channel against the channels open returns, a new one for each case with
// the platform's side of it, each case in a bubble of testing/synctest.
func Contract(t *testing.T, open func(t *testing.T) (channel.Channel, Platform)) {
	t.Helper()
	offered, _ := open(t)
	for _, s := range scenarios(offered) {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				c, p := open(t)
				s.run(t, c, p)
			})
		})
	}
}

// scenarios returns the cases of the contract a channel as c has: the cases of the port, and the cases of each
// optional port c offers.
func scenarios(c channel.Channel) []scenario {
	cases := []scenario{
		{name: "an_arrival_is_handed_over_with_every_field", run: arrivals},
		{name: "an_error_of_accept_ends_Receive_with_that_error", run: refusedArrival},
		{name: "Receive_whose_context_ends_returns_the_contexts_error", run: endedContext},
		{name: "Send_posts_one_message_a_call_and_tells_whether_one_follows", run: sends},
		{name: "a_part_that_is_not_a_message_of_the_text_is_refused_and_nothing_is_posted", run: partOutside},
		{name: "a_send_the_platform_refuses_for_good_is_refused_with_the_platforms_text", run: refusedSend},
		{name: "a_send_that_did_not_arrive_is_an_error_that_is_not_a_refusal", run: lostSend},
	}
	if _, ok := c.(channel.Drafts); ok {
		cases = append(cases, scenario{name: "Drafts_a_draft_has_no_outcome_and_the_answer_is_sent_all_the_same", run: draft})
	}
	if _, ok := c.(channel.Approvals); ok {
		cases = append(cases, scenario{name: "Approvals_a_card_is_a_message_with_buttons_until_it_is_resolved", run: card})
	}
	if _, ok := c.(channel.Choices); ok {
		cases = append(cases, scenario{name: "Choices_a_text_has_one_button_per_choice_and_a_press_arrives_as_its_choice", run: choices})
	}
	if _, ok := c.(channel.Menu); ok {
		cases = append(cases, scenario{name: "Menu_the_commands_set_are_all_the_platform_offers_and_none_leaves_it_none", run: menu})
	}
	if _, ok := c.(channel.Recovery); ok {
		// Pipeline: The channel Recovery contract signals once after a failed poll.
		cases = append(cases, scenario{name: "Recovery_a_poll_after_a_failed_poll_signals_once_and_not_after_two_successes", run: recovery})
	}
	if _, ok := c.(channel.ProgressReporter); ok {
		// Pipeline: Channel progress contract runs on channels implementing ProgressReporter
		cases = append(cases, scenario{name: "ProgressReporter_a_progress_operation_posts_one_message_and_updates_in_place", run: progress})
	}
	if _, ok := c.(channel.MediaOptionSender); ok {
		cases = append(cases, scenario{name: "MediaOptionSender_sends_photo_and_document_with_options_and_refuses", run: mediaOptions})
	}
	if _, ok := c.(channel.RichActions); ok {
		cases = append(cases, scenario{name: "RichActions_react_edit_pin_poll_action_and_refuses", run: richActions})
	}
	if _, ok := c.(channel.StickerSender); ok {
		cases = append(cases, scenario{name: "StickerSender_stickers_and_animations_and_refuses", run: stickerSender})
	}
	if _, ok := c.(channel.ReplySender); ok {
		cases = append(cases, scenario{name: "ReplySender_sends_targeted_reply_with_choices_and_refuses", run: replySender})
	}
	if _, ok := c.(channel.MessageDeleter); ok {
		cases = append(cases, scenario{name: "MessageDeleter_deletes_message_and_refuses", run: messageDeleter})
	}
	if _, ok := c.(channel.GroupLeaver); ok {
		cases = append(cases, scenario{name: "GroupLeaver_leaves_chat_and_refuses_invalid_or_rejected", run: groupLeaver})
	}
	return cases
}

// RichContract verifies MediaOptionSender, RichActions, StickerSender, ReplySender, and MessageDeleter against open.
func RichContract(t *testing.T, open func(t *testing.T) (channel.Channel, Platform)) {
	// Pipeline: Optional rich interfaces pass channel contract suite
	t.Helper()
	for _, s := range []scenario{
		{name: "MediaOptionSender_sends_photo_and_document_with_options_and_refuses", run: mediaOptions},
		{name: "RichActions_react_edit_pin_poll_action_and_refuses", run: richActions},
		{name: "StickerSender_stickers_and_animations_and_refuses", run: stickerSender},
		{name: "ReplySender_sends_targeted_reply_with_choices_and_refuses", run: replySender},
		{name: "MessageDeleter_deletes_message_and_refuses", run: messageDeleter},
	} {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				c, p := open(t)
				s.run(t, c, p)
			})
		})
	}
}

// port returns the optional port P of c, which a case of that port is run on.
func port[P any](tb testing.TB, c channel.Channel) P {
	tb.Helper()
	offered, ok := c.(P)
	if !ok {
		tb.Fatalf("the channel %T does not offer %T; want it to, as the channel its cases were listed for does", c, (*P)(nil))
	}
	return offered
}

// listen runs Receive of c until end is called, and returns what it hands over, each arrival answered with refusal,
// and the error it ends with.
func listen(tb testing.TB, c channel.Channel, refusal error) (handed <-chan channel.Inbound, ended <-chan error, end context.CancelFunc) {
	tb.Helper()
	ctx, cancel := context.WithCancel(tb.Context())
	in, out := make(chan channel.Inbound, 1), make(chan error, 1)
	go func() {
		out <- c.Receive(ctx, func(_ context.Context, m channel.Inbound) error {
			in <- m
			return refusal
		})
	}()
	return in, out, cancel
}

// handsOver checks that the listening channel hands arrival, which p delivers, over as p delivered it, and returns it
// as handed over.
func handsOver(tb testing.TB, p Platform, handed <-chan channel.Inbound, arrival channel.Inbound) channel.Inbound {
	tb.Helper()
	want := p.Deliver(arrival)
	synctest.Wait()
	select {
	case got := <-handed:
		if !reflect.DeepEqual(got, want) {
			tb.Errorf("Receive handed over %+v; want %+v", got, want)
		}
		return got
	default:
		tb.Errorf("Receive handed over nothing; want %+v", want)
		return channel.Inbound{}
	}
}

func arrivals(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	handed, _, end := listen(tb, c, nil)
	defer end()
	seen := map[string]bool{}
	for _, arrival := range []channel.Inbound{
		{Sender: sender, Address: address, Text: "hello"},
		{Sender: sender, Address: address, Text: "/engine native", Command: "engine", Words: []string{"native"}},
		{Sender: sender, Address: address, Press: channel.ApprovalPress{ID: "7-1", Approved: true}},
		{Sender: sender, Address: address, Press: channel.ChoicePress{ID: "colour:blue"}},
	} {
		got := handsOver(tb, p, handed, arrival)
		if got.ID == "" || seen[got.ID] {
			tb.Errorf("Receive handed %+v over under the identifier %q; want an identifier of its own", arrival, got.ID)
		}
		seen[got.ID] = true
	}
}

func refusedArrival(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	failure := errors.New("the journal failed")
	_, ended, end := listen(tb, c, failure)
	defer end()
	p.Deliver(channel.Inbound{Sender: sender, Address: address, Text: "hello"})
	synctest.Wait()
	select {
	case err := <-ended:
		if !errors.Is(err, failure) {
			tb.Errorf("Receive whose accept returned %v = %v; want that error", failure, err)
		}
	default:
		tb.Errorf("Receive whose accept returned %v goes on; want it ended with that error", failure)
	}
}

func endedContext(tb testing.TB, c channel.Channel, _ Platform) {
	tb.Helper()
	_, ended, end := listen(tb, c, nil)
	synctest.Wait()
	select {
	case err := <-ended:
		tb.Errorf("Receive = %v while its context lasts; want it to go on", err)
	default:
	}
	end()
	synctest.Wait()
	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			tb.Errorf("Receive whose context ended = %v; want %v", err, context.Canceled)
		}
	default:
		tb.Errorf("Receive whose context ended goes on; want %v", context.Canceled)
	}
}

func sends(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	long := p.TwoMessages()
	for posted, send := range []struct {
		text string
		part int
		more bool
	}{{text: "hello"}, {text: long, more: true}, {text: long, part: 1}} {
		more, err := c.Send(tb.Context(), address, send.text, send.part)
		if err != nil || more != send.more || p.Posted() != posted+1 {
			tb.Errorf("Send(%q, %.20q, %d) = %v, %v, and the platform took %d messages; want %v, nil and %d",
				address, send.text, send.part, more, err, p.Posted(), send.more, posted+1)
		}
	}
}

func partOutside(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	for _, part := range []int{1, -1} {
		if _, err := c.Send(tb.Context(), address, "hello", part); !errors.Is(err, channel.ErrRefused) || p.Posted() != 0 {
			tb.Errorf("Send(%q, %q, %d) = %v, and the platform took %d messages; want %v and none",
				address, "hello", part, err, p.Posted(), channel.ErrRefused)
		}
	}
}

func refusedSend(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	const text = "the chat is closed"
	p.Refuse(text)
	_, err := c.Send(tb.Context(), address, "hello", 0)
	if !errors.Is(err, channel.ErrRefused) || !strings.Contains(err.Error(), text) || p.Posted() != 0 {
		tb.Errorf("Send(%q, %q, 0) the platform refuses for good with %q = %v, and the platform took %d messages; want %v with that text and none",
			address, "hello", text, err, p.Posted(), channel.ErrRefused)
	}
}

func lostSend(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	p.Lose()
	if _, err := c.Send(tb.Context(), address, "hello", 0); err == nil || errors.Is(err, channel.ErrRefused) {
		tb.Errorf("Send(%q, %q, 0) that did not arrive = %v; want an error that is not %v", address, "hello", err, channel.ErrRefused)
	}
}

func draft(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	port[channel.Drafts](tb, c).Draft(tb.Context(), address, 1, channel.Draft{Text: "hel", Thinking: "A greeting."})
	if p.Posted() != 0 {
		tb.Errorf("Draft(%q, 1) left the platform with %d messages; want none, a draft is no message", address, p.Posted())
	}
	if more, err := c.Send(tb.Context(), address, "hello", 0); more || err != nil || p.Posted() != 1 {
		tb.Errorf("Send(%q, %q, 0) after a draft = %v, %v, and the platform took %d messages; want false, nil and 1", address, "hello", more, err, p.Posted())
	}
}

func card(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	approvals := port[channel.Approvals](tb, c)
	asked := channel.ApprovalCard{ID: "7-1", Tool: "delete_note", Description: "Deletes a note.", Arguments: `{"path":"old.md"}`}
	message, err := approvals.SendApproval(tb.Context(), address, asked)
	if err != nil || message == "" || p.Posted() != 1 || len(p.Buttons(0)) == 0 {
		tb.Fatalf("SendApproval(%q, %+v) = %q, %v, and the platform took %d messages; want the identifier of the one message, which has buttons",
			address, asked, message, err, p.Posted())
	}
	if err := approvals.ResolveApproval(tb.Context(), address, message); err != nil || len(p.Buttons(0)) != 0 {
		tb.Errorf("ResolveApproval(%q, %q) = %v, and its message has the buttons %q; want nil and none", address, message, err, p.Buttons(0))
	}
}

func choices(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	offered := []channel.Choice{{ID: "colour:red", Label: "red"}, {ID: "colour:blue", Label: "blue"}}
	err := port[channel.Choices](tb, c).SendChoices(tb.Context(), address, "Colour: green", offered)
	if err != nil || p.Posted() != 1 || !slices.Equal(p.Buttons(0), []string{"red", "blue"}) {
		tb.Fatalf("SendChoices(%q, %q, %+v) = %v, and the platform took %d messages; want nil and one, with the buttons %q",
			address, "Colour: green", offered, err, p.Posted(), []string{"red", "blue"})
	}
	handed, _, end := listen(tb, c, nil)
	defer end()
	handsOver(tb, p, handed, channel.Inbound{Sender: sender, Address: address, Press: channel.ChoicePress{ID: "colour:blue"}})
}

func menu(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	shown := port[channel.Menu](tb, c)
	for _, commands := range [][]channel.Command{
		{{Name: "colour", Description: "Show the colour"}, {Name: "size", Description: "Show the size"}},
		{{Name: "shape", Description: "Show the shape"}},
		nil,
	} {
		if err := shown.SetMenu(tb.Context(), commands); err != nil || !slices.Equal(p.Offered(), commands) || p.Posted() != 0 {
			tb.Errorf("SetMenu(%+v) = %v, and the platform offers %+v and took %d messages; want nil, those commands alone and no message",
				commands, err, p.Offered(), p.Posted())
		}
	}
}

func recovery(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	rec := port[channel.Recovery](tb, c)
	p.FailPoll()
	handed, _, end := listen(tb, c, nil)
	defer end()

	handsOver(tb, p, handed, channel.Inbound{Sender: sender, Address: address, Text: "after failure"})
	select {
	case <-rec.Recovered():
	default:
		tb.Fatalf("Recovered() had no signal after a failed poll followed by a success")
	}

	handsOver(tb, p, handed, channel.Inbound{Sender: sender, Address: address, Text: "second success"})
	select {
	case <-rec.Recovered():
		tb.Errorf("Recovered() received a signal after two consecutive successes; want none")
	default:
	}
}

func progress(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	reporter := port[channel.ProgressReporter](tb, c)
	handle, err := reporter.StartProgress(tb.Context(), address, "Transfer")
	if err != nil || handle == nil || p.Posted() != 1 {
		tb.Fatalf("StartProgress = %v, %v, posted=%d; want non-nil handle, nil error, posted=1", handle, err, p.Posted())
	}
	if err := handle.Update(tb.Context(), channel.Progress{Current: 50, Total: 100}); err != nil || p.Posted() != 1 {
		tb.Errorf("Update = %v, posted=%d; want nil and posted=1", err, p.Posted())
	}
	if err := handle.Done(tb.Context(), "Complete"); err != nil || p.Posted() != 1 {
		tb.Errorf("Done = %v, posted=%d; want nil and posted=1", err, p.Posted())
	}
	second, err := reporter.StartProgress(tb.Context(), address, "Backup")
	if err != nil || second == nil || p.Posted() != 2 {
		tb.Fatalf("second StartProgress = %v, %v, posted=%d; want non-nil handle, nil error, posted=2", second, err, p.Posted())
	}
	if err := second.Fail(tb.Context(), "network lost"); err != nil || p.Posted() != 2 {
		tb.Errorf("Fail = %v, posted=%d; want nil and posted=2", err, p.Posted())
	}
}

func assertRefused(tb testing.TB, op string, err error) {
	tb.Helper()
	if !errors.Is(err, channel.ErrRefused) {
		tb.Errorf("%s after Refuse = %v; want %v", op, err, channel.ErrRefused)
	}
}

func mediaOptions(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	sender := port[channel.MediaOptionSender](tb, c)
	photo := channel.Attachment{Name: "pic.png", MimeType: "image/png", Data: []byte("png")}
	if err := sender.SendPhotoOptions(tb.Context(), address, photo, channel.PhotoOptions{Caption: "look", Spoiler: true, ReplyTo: "1"}); err != nil || p.Posted() != 1 {
		tb.Fatalf("SendPhotoOptions = %v, posted=%d; want nil and 1", err, p.Posted())
	}
	doc := channel.Attachment{Name: "note.txt", MimeType: "text/plain", Data: []byte("hi")}
	if err := sender.SendDocumentOptions(tb.Context(), address, doc, channel.DocumentOptions{Caption: "doc", ReplyTo: "1"}); err != nil || p.Posted() != 2 {
		tb.Fatalf("SendDocumentOptions = %v, posted=%d; want nil and 2", err, p.Posted())
	}
	p.Refuse("the chat is closed")
	assertRefused(tb, "SendPhotoOptions", sender.SendPhotoOptions(tb.Context(), address, photo, channel.PhotoOptions{}))
	assertRefused(tb, "SendDocumentOptions", sender.SendDocumentOptions(tb.Context(), address, doc, channel.DocumentOptions{}))
}

func richActions(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	actions := port[channel.RichActions](tb, c)
	poll := channel.Poll{Question: "Pick?", Options: []string{"A", "B"}, Anonymous: true, ReplyTo: "1"}
	msgID, err := actions.SendPoll(tb.Context(), address, poll)
	if err != nil || msgID == "" || p.Posted() != 1 {
		tb.Fatalf("SendPoll = %q, %v, posted=%d; want non-empty id, nil, posted=1", msgID, err, p.Posted())
	}
	for _, step := range []struct {
		name string
		err  error
	}{
		{"React", actions.React(tb.Context(), address, msgID, "👍")},
		{"Edit", actions.Edit(tb.Context(), address, msgID, "Updated")},
		{"Pin", actions.Pin(tb.Context(), address, msgID, false)},
		{"Unpin", actions.Pin(tb.Context(), address, msgID, true)},
		{"SendAction", actions.SendAction(tb.Context(), address, "typing")},
	} {
		if step.err != nil {
			tb.Errorf("%s = %v; want nil", step.name, step.err)
		}
	}
	p.Refuse("the chat is closed")
	_, pollErr := actions.SendPoll(tb.Context(), address, poll)
	assertRefused(tb, "SendPoll", pollErr)
	assertRefused(tb, "React", actions.React(tb.Context(), address, msgID, "👍"))
	assertRefused(tb, "Edit", actions.Edit(tb.Context(), address, msgID, "Updated"))
	assertRefused(tb, "Pin", actions.Pin(tb.Context(), address, msgID, false))
	assertRefused(tb, "SendAction", actions.SendAction(tb.Context(), address, "typing"))
}

func stickerSender(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	stickers := port[channel.StickerSender](tb, c)
	if _, err := stickers.StickerSet(tb.Context(), "duq_pack"); err != nil {
		tb.Fatalf("StickerSet = %v; want nil", err)
	}
	stkID, err := stickers.SendSticker(tb.Context(), address, "stk-1", "1")
	if err != nil || stkID == "" || p.Posted() != 1 {
		tb.Fatalf("SendSticker = %q, %v, posted=%d; want id, nil, posted=1", stkID, err, p.Posted())
	}
	anim := channel.Attachment{Name: "anim.gif", MimeType: "image/gif", Data: []byte("GIF89a")}
	animID, err := stickers.SendAnimation(tb.Context(), address, anim, "", "hi", "1")
	if err != nil || animID == "" || p.Posted() != 2 {
		tb.Fatalf("SendAnimation = %q, %v, posted=%d; want id, nil, posted=2", animID, err, p.Posted())
	}
	p.Refuse("the chat is closed")
	_, setErr := stickers.StickerSet(tb.Context(), "duq_pack")
	assertRefused(tb, "StickerSet", setErr)
	_, stkErr := stickers.SendSticker(tb.Context(), address, "stk-1", "")
	assertRefused(tb, "SendSticker", stkErr)
	_, animErr := stickers.SendAnimation(tb.Context(), address, anim, "", "", "")
	assertRefused(tb, "SendAnimation", animErr)
}

func replySender(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	replies := port[channel.ReplySender](tb, c)
	msgID, err := replies.SendReply(tb.Context(), address, channel.Reply{
		Text:    "Hello",
		ReplyTo: "1",
		Quote:   "q",
		Choices: []channel.Choice{{Label: "Yes"}, {ID: "no", Label: "No"}},
	})
	if err != nil || msgID == "" || p.Posted() != 1 || !slices.Equal(p.Buttons(0), []string{"Yes", "No"}) {
		tb.Fatalf("SendReply = %q, %v, posted=%d, buttons=%v; want id, nil, 1, [Yes No]", msgID, err, p.Posted(), p.Buttons(0))
	}
	p.Refuse("the chat is closed")
	_, replyErr := replies.SendReply(tb.Context(), address, channel.Reply{Text: "Blocked"})
	assertRefused(tb, "SendReply", replyErr)
}

func messageDeleter(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	deleter := port[channel.MessageDeleter](tb, c)
	if err := deleter.Delete(tb.Context(), address, "101"); err != nil {
		tb.Fatalf("Delete(%q, %q) = %v; want nil", address, "101", err)
	}
	assertRefused(tb, "Delete empty address", deleter.Delete(tb.Context(), "", "101"))
	assertRefused(tb, "Delete empty message_id", deleter.Delete(tb.Context(), address, ""))
	p.Refuse("the chat is closed")
	assertRefused(tb, "Delete", deleter.Delete(tb.Context(), address, "101"))
}

func groupLeaver(tb testing.TB, c channel.Channel, p Platform) {
	tb.Helper()
	leaver := port[channel.GroupLeaver](tb, c)
	if err := leaver.LeaveChat(tb.Context(), address); err != nil {
		tb.Fatalf("LeaveChat(%q) = %v; want nil", address, err)
	}
	assertRefused(tb, "LeaveChat empty", leaver.LeaveChat(tb.Context(), ""))
	p.Refuse("the chat is closed")
	assertRefused(tb, "LeaveChat", leaver.LeaveChat(tb.Context(), address))
}
