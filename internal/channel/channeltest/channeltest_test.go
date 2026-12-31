package channeltest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Pipeline: Channel progress contract runs on channels implementing ProgressReporter
func TestPipelineTheChannelInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	for name, view := range map[string]func(*Channel) channel.Channel{
		"plain": (*Channel).Plain, "approvals": (*Channel).Approvals, "choices": (*Channel).Choices, "drafts": (*Channel).Drafts,
		"menu": (*Channel).Menu, "progress": (*Channel).Progress, "rich": (*Channel).Rich,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			Contract(t, func(*testing.T) (channel.Channel, Platform) {
				c := New("memory")
				return view(c), c
			})
		})
	}
}

func TestPipelineTheChannelInMemoryTellsTheButtonsOfWhatItTook(t *testing.T) {
	t.Parallel()
	c := New("memory")
	if err := c.SendChoices(t.Context(), "42", "Pick", []channel.Choice{{ID: "1", Label: "a"}, {ID: "2", Label: "b"}}); err != nil {
		t.Fatalf("SendChoices = %v; want nil", err)
	}
	message, err := c.SendApproval(t.Context(), "42", channel.ApprovalCard{ID: "7-1", Tool: "delete_note"})
	if err != nil {
		t.Fatalf("SendApproval = %v; want nil", err)
	}
	if err := c.ResolveApproval(t.Context(), "42", message); err != nil {
		t.Fatalf("ResolveApproval(%q) = %v; want nil", message, err)
	}
	if c.Posted() != 2 || !slices.Equal(c.Buttons(0), []string{"a", "b"}) || len(c.Buttons(1)) != 0 {
		t.Errorf("the platform's side tells %d messages, the first with the buttons %q, the second with %q; want 2, with %q and none",
			c.Posted(), c.Buttons(0), c.Buttons(1), []string{"a", "b"})
	}
}

// Pipeline: The case of the menu runs on the channels that offer it.
func TestPipelineTheCasesOfAnOptionalPortRunOnTheChannelsThatOfferIt(t *testing.T) {
	t.Parallel()
	// optional returns the ports the cases listed for c are of: the word before the first underscore of each name
	// that begins with the name of an optional port.
	optional := func(c channel.Channel) []string {
		var ports []string
		for _, s := range scenarios(c) {
			if name, _, _ := strings.Cut(s.name, "_"); slices.Contains([]string{"Drafts", "Approvals", "Choices", "Menu", "ProgressReporter"}, name) {
				ports = append(ports, name)
			}
		}
		return ports
	}
	if got := optional(New("memory").Plain()); len(got) != 0 {
		t.Errorf("the plain channel in memory has cases of the ports %q; want none", got)
	}
	if got, want := optional(New("memory").Choices()), []string{"Approvals", "Choices"}; !slices.Equal(got, want) {
		t.Errorf("the channel in memory with choices has cases of the ports %q; want %q", got, want)
	}
	if got, want := optional(New("memory").Menu()), []string{"Approvals", "Menu"}; !slices.Equal(got, want) {
		t.Errorf("the channel in memory with a menu has cases of the ports %q; want %q", got, want)
	}
	if got, want := optional(New("memory").Progress()), []string{"Approvals", "ProgressReporter"}; !slices.Equal(got, want) {
		t.Errorf("the channel in memory with progress has cases of the ports %q; want %q", got, want)
	}
}

// Pipeline: Optional rich interfaces pass channel contract suite
func TestPipelineOptionalRichInterfacesPassChannelContractSuite(t *testing.T) {
	t.Parallel()
	RichContract(t, func(*testing.T) (channel.Channel, Platform) {
		c := New("memory")
		return c.Rich(), c
	})
}

func TestChanneltestRichRecordersAndStickerSet(t *testing.T) {
	t.Parallel()
	c := New("memory")
	wantStickers := []channel.Sticker{{FileID: "s1", Emoji: "🦆", SetName: "duq_pack"}}
	c.SetStickerSet("duq_pack", wantStickers)
	gotStickers, err := c.StickerSet(t.Context(), "duq_pack")
	if err != nil || !slices.Equal(gotStickers, wantStickers) {
		t.Fatalf("StickerSet = %+v, %v; want %+v, nil", gotStickers, err, wantStickers)
	}
	if _, err := c.SendReply(t.Context(), "42", channel.Reply{Text: "hi", ReplyTo: "1", Choices: []channel.Choice{{Label: "Ok"}}}); err != nil {
		t.Fatalf("SendReply = %v; want nil", err)
	}
	if err := c.React(t.Context(), "42", "1", "👍"); err != nil {
		t.Fatalf("React = %v; want nil", err)
	}
	if err := c.Edit(t.Context(), "42", "1", "edited"); err != nil {
		t.Fatalf("Edit = %v; want nil", err)
	}
	if err := c.Pin(t.Context(), "42", "1", false); err != nil {
		t.Fatalf("Pin = %v; want nil", err)
	}
	if err := c.Delete(t.Context(), "42", "1"); err != nil {
		t.Fatalf("Delete = %v; want nil", err)
	}
	if _, err := c.SendPoll(t.Context(), "42", channel.Poll{Question: "Q", Options: []string{"A", "B"}}); err != nil {
		t.Fatalf("SendPoll = %v; want nil", err)
	}
	if err := c.SendAction(t.Context(), "42", "typing"); err != nil {
		t.Fatalf("SendAction = %v; want nil", err)
	}
	if _, err := c.SendSticker(t.Context(), "42", "s1", "1"); err != nil {
		t.Fatalf("SendSticker = %v; want nil", err)
	}
	if _, err := c.SendAnimation(t.Context(), "42", channel.Attachment{Name: "a.gif", Data: []byte("g")}, "a1", "cap", "1"); err != nil {
		t.Fatalf("SendAnimation = %v; want nil", err)
	}
	if err := c.SendPhotoOptions(t.Context(), "42", channel.Attachment{Name: "p.jpg", Data: []byte("p")}, channel.PhotoOptions{Spoiler: true}); err != nil {
		t.Fatalf("SendPhotoOptions = %v; want nil", err)
	}
	if err := c.SendDocumentOptions(t.Context(), "42", channel.Attachment{Name: "d.txt", Data: []byte("d")}, channel.DocumentOptions{ReplyTo: "1"}); err != nil {
		t.Fatalf("SendDocumentOptions = %v; want nil", err)
	}
	if len(c.RecordedReplies()) != 1 || len(c.RecordedReactions()) != 1 || len(c.RecordedEdits()) != 1 ||
		len(c.RecordedPins()) != 1 || len(c.RecordedDeletes()) != 1 || len(c.RecordedPolls()) != 1 || len(c.RecordedActions()) != 1 ||
		len(c.RecordedStickers()) != 1 || len(c.RecordedAnimations()) != 1 ||
		len(c.RecordedPhotoOptions()) != 1 || len(c.RecordedDocumentOptions()) != 1 {
		t.Fatalf("recorded slices did not capture all rich calls")
	}
	if err := c.React(t.Context(), "", "1", "👍"); !errors.Is(err, channel.ErrRefused) {
		t.Errorf("React empty address = %v; want ErrRefused", err)
	}
}

func TestChanneltestGroupLeaverRecordsAndRefuses(t *testing.T) {
	t.Parallel()
	c := New("memory")
	if err := c.LeaveChat(t.Context(), "-1001"); err != nil {
		t.Fatalf("LeaveChat = %v; want nil", err)
	}
	if err := c.LeaveChat(t.Context(), ""); !errors.Is(err, channel.ErrRefused) {
		t.Fatalf("LeaveChat empty = %v; want ErrRefused", err)
	}
	if got := c.LeftChats(); !slices.Equal(got, []string{"-1001"}) {
		t.Fatalf("LeftChats = %q; want [-1001]", got)
	}
	c.Refuse("blocked")
	if err := c.LeaveChat(t.Context(), "-1002"); !errors.Is(err, channel.ErrRefused) {
		t.Fatalf("LeaveChat after Refuse = %v; want ErrRefused", err)
	}
	if got := c.LeftChats(); !slices.Equal(got, []string{"-1001"}) {
		t.Fatalf("LeftChats after Refuse = %q; want [-1001]", got)
	}
	for name, view := range map[string]channel.Channel{
		"Approvals": c.Approvals(),
		"Choices":   c.Choices(),
		"Rich":      c.Rich(),
	} {
		if _, ok := view.(channel.GroupLeaver); !ok {
			t.Errorf("%s view does not implement channel.GroupLeaver", name)
		}
	}
}

func TestChanneltestProgressTracksPinDedupeAndClose(t *testing.T) {
	t.Parallel()
	c := New("memory")
	h, err := c.StartProgress(t.Context(), "42", "Sync")
	if err != nil {
		t.Fatalf("StartProgress = %v; want nil", err)
	}
	if _, pinned, closed, ok := c.ProgressState(0); !ok || !pinned || closed {
		t.Fatalf("initial ProgressState = pinned:%v closed:%v ok:%v; want true, false, true", pinned, closed, ok)
	}
	p := channel.Progress{Current: 50, Total: 100}
	if err := h.Update(t.Context(), p); err != nil {
		t.Fatalf("Update = %v; want nil", err)
	}
	callsAfterFirst := len(c.Calls())
	if err := h.Update(t.Context(), p); err != nil {
		t.Fatalf("duplicate Update = %v; want nil", err)
	}
	if len(c.Calls()) != callsAfterFirst {
		t.Errorf("duplicate Update recorded an extra call: %v", c.Calls())
	}
	if err := h.Done(t.Context(), "ok"); err != nil {
		t.Fatalf("Done = %v; want nil", err)
	}
	text, pinned, closed, ok := c.ProgressState(0)
	if !ok || pinned || !closed || !strings.Contains(text, "✓ Sync") {
		t.Errorf("final ProgressState = %q pinned:%v closed:%v ok:%v", text, pinned, closed, ok)
	}
	callsAfterDone := len(c.Calls())
	if err := h.Update(t.Context(), channel.Progress{Current: 90, Total: 100}); err != nil {
		t.Errorf("Update after Done = %v; want nil", err)
	}
	if err := h.Fail(t.Context(), "ignored"); err != nil {
		t.Errorf("Fail after Done = %v; want nil", err)
	}
	if len(c.Calls()) != callsAfterDone {
		t.Errorf("calls after Done recorded extra entries: %v", c.Calls())
	}
	c.Refuse("blocked")
	if _, err := c.StartProgress(t.Context(), "42", "Fail"); !errors.Is(err, channel.ErrRefused) {
		t.Errorf("StartProgress on refused channel = %v; want %v", err, channel.ErrRefused)
	}
}

// recording is a testing.TB that records the failures a case reports to it in place of failing its test.
type recording struct {
	testing.TB
	failures []string
}

func (r *recording) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

// broken runs the case run in a bubble on the channel in memory as breaking shows it, and returns the failures the
// case reported.
func broken(t *testing.T, run func(testing.TB, channel.Channel, Platform), breaking func(channel.Channel) channel.Channel) []string {
	t.Helper()
	r := &recording{TB: t}
	synctest.Test(t, func(t *testing.T) {
		r.TB = t
		c := New("memory")
		run(r, breaking(c), c)
	})
	return r.failures
}

// plainRefusal is a channel whose refused send is an error that is not channel.ErrRefused.
type plainRefusal struct{ channel.Channel }

func (c plainRefusal) Send(ctx context.Context, address, text string, part int) (bool, error) {
	more, err := c.Channel.Send(ctx, address, text, part)
	if errors.Is(err, channel.ErrRefused) {
		return more, errors.New(strings.TrimPrefix(err.Error(), channel.ErrRefused.Error()))
	}
	return more, err
}

func TestPipelineAChannelThatBreaksAPromiseFailsTheSuite(t *testing.T) {
	t.Parallel()
	failures := broken(t, refusedSend, func(c channel.Channel) channel.Channel { return plainRefusal{c} })
	if len(failures) != 1 || !strings.Contains(failures[0], "want "+channel.ErrRefused.Error()) {
		t.Errorf("the case of the refused send on a channel that returns a plain error reported %q; want one failure that names %q", failures, channel.ErrRefused)
	}
}

// wordless is a channel that hands every arrival over without its words.
type wordless struct{ channel.Channel }

func (c wordless) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	return c.Channel.Receive(ctx, func(ctx context.Context, m channel.Inbound) error {
		m.Words = nil
		return accept(ctx, m)
	})
}

func TestPipelineAnArrivalThatLosesAFieldFailsTheSuite(t *testing.T) {
	t.Parallel()
	failures := broken(t, arrivals, func(c channel.Channel) channel.Channel { return wordless{c} })
	if len(failures) != 1 || !strings.Contains(failures[0], "Words:[native]") {
		t.Errorf("the case of the arrivals on a channel that loses the words reported %q; want one failure that names the words of the command", failures)
	}
}
