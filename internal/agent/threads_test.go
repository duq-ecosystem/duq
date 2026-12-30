package agent

import (
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func TestPipelineMultiSessionThreadsStayIsolatedAcrossTurnsCompactionAndSnapshot(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Fits = func(req engine.Request) bool {
			// Force compaction in the group thread once 2 prior turns (4 msgs) + new turn (1 msg) = 5 msgs.
			if len(req.Messages) > 0 && strings.Contains(req.Messages[len(req.Messages)-1].Text(), compaction) {
				return true
			}
			return len(req.Messages) <= 4
		}
		p.KeepTurns = 1

		var requests []engine.Request
		p.Engine = enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			requests = append(requests, req)
			last := req.Messages[len(req.Messages)-1].Text()
			if last == compaction {
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "group-summary")}, nil
			}
			switch {
			case strings.Contains(last, "main-"):
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ans-"+last), Session: "sess-main"}, nil
			case strings.Contains(last, "group-"):
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ans-"+last), Session: "sess-group"}, nil
			default:
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ans-"+last), Session: "sess-dm"}, nil
			}
		})

		a := started(t, p)

		// Put turns into main, group:telegram:-1001, and dm:telegram:77 directly via ledger.
		if err := a.ledger.put(t.Context(), "m1", inputData{
			Kind: kindMessage, Channel: "example", Address: owner, User: owner,
			Message: dialog.TextMessage(dialog.User, "main-secret"),
		}); err != nil {
			t.Fatal(err)
		}
		if err := a.ledger.put(t.Context(), "g1", inputData{
			Kind: kindMessage, Session: "group:telegram:-1001", Channel: "example", Address: "-1001", User: "u1",
			Message: dialog.TextMessage(dialog.User, "group-1"),
		}); err != nil {
			t.Fatal(err)
		}
		if err := a.ledger.put(t.Context(), "d1", inputData{
			Kind: kindMessage, Session: "dm:telegram:77", Channel: "example", Address: "77", User: "77",
			Message: dialog.TextMessage(dialog.User, "dm-1"),
		}); err != nil {
			t.Fatal(err)
		}
		if err := a.ledger.put(t.Context(), "g2", inputData{
			Kind: kindMessage, Session: "group:telegram:-1001", Channel: "example", Address: "-1001", User: "u2",
			Message: dialog.TextMessage(dialog.User, "group-2"),
		}); err != nil {
			t.Fatal(err)
		}
		// Trigger compaction in group:telegram:-1001 on g3.
		if err := a.ledger.put(t.Context(), "g3", inputData{
			Kind: kindMessage, Session: "group:telegram:-1001", Channel: "example", Address: "-1001", User: "u1",
			Message: dialog.TextMessage(dialog.User, "group-3"),
		}); err != nil {
			t.Fatal(err)
		}
		if err := a.ledger.put(t.Context(), "m2", inputData{
			Kind: kindMessage, Channel: "example", Address: owner, User: owner,
			Message: dialog.TextMessage(dialog.User, "main-next"),
		}); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		ran := make(chan error, 1)
		go func() { ran <- a.Run(ctx) }()
		synctest.Wait()
		cancel()
		if err := <-ran; err != nil {
			t.Fatal(err)
		}
		_ = ch

		var compactReq, group3Req, main2Req, dm1Req *engine.Request
		for i := range requests {
			req := &requests[i]
			last := req.Messages[len(req.Messages)-1].Text()
			switch {
			case last == compaction:
				compactReq = req
			case strings.Contains(last, "group-3"):
				group3Req = req
			case strings.Contains(last, "main-next"):
				main2Req = req
			case strings.Contains(last, "dm-1"):
				dm1Req = req
			}
		}
		if compactReq == nil || group3Req == nil || main2Req == nil || dm1Req == nil {
			t.Fatalf("missing expected requests: compact=%v group3=%v main2=%v dm1=%v", compactReq != nil, group3Req != nil, main2Req != nil, dm1Req != nil)
		}

		// Compaction request in group must contain only group-1 (keeping group-2), never main or dm.
		for _, m := range compactReq.Messages {
			if strings.Contains(m.Text(), "main-") || strings.Contains(m.Text(), "dm-") {
				t.Errorf("group compaction leaked non-group message: %q", m.Text())
			}
		}
		if len(compactReq.Messages) != 3 || !strings.Contains(compactReq.Messages[0].Text(), "group-1") {
			t.Errorf("group compaction messages = %+v; want group-1 + answer + compaction prompt", compactReq.Messages)
		}

		// group-3 after compaction sees group-summary, group-2, and group-3, with empty session (reset by compaction).
		if !strings.Contains(group3Req.Summary, "group-summary") || group3Req.Session != "" {
			t.Errorf("group3Req = (summary=%q, session=%q); want group-summary and empty session", group3Req.Summary, group3Req.Session)
		}
		for _, m := range group3Req.Messages {
			if strings.Contains(m.Text(), "main-") || strings.Contains(m.Text(), "dm-") {
				t.Errorf("group3Req leaked non-group message: %q", m.Text())
			}
		}

		// dm-1 sees only itself and empty session.
		if len(dm1Req.Messages) != 1 || dm1Req.Summary != "" || dm1Req.Session != "" {
			t.Errorf("dm1Req = %+v; want 1 message, empty summary and session", dm1Req)
		}

		// main-next sees only main-secret + ans-main-secret + main-next, empty summary, and sess-main.
		if main2Req.Summary != "" || main2Req.Session != "sess-main" {
			t.Errorf("main2Req = (summary=%q, session=%q); want empty summary and sess-main", main2Req.Summary, main2Req.Session)
		}
		wantMain := []dialog.Message{
			user("[channel: example, modality: text]\nmain-secret"),
			assistant("ans-[channel: example, modality: text]\nmain-secret"),
			user("[channel: example, modality: text]\nmain-next"),
		}
		if !reflect.DeepEqual(main2Req.Messages, wantMain) {
			t.Errorf("main2Req.Messages = %+v; want %+v", main2Req.Messages, wantMain)
		}

		// Snapshot must contain ONLY main turns and summary (never group or dm).
		snap := a.Snapshot()
		if snap == nil {
			t.Fatal("Snapshot() = nil")
		}
		if snap.Summary != "" {
			t.Errorf("Snapshot().Summary = %q; want empty (group summary must not leak)", snap.Summary)
		}
		for _, m := range append(slices.Clone(snap.Messages), snap.TalkerMessages...) {
			if strings.Contains(m.Text(), "group-") || strings.Contains(m.Text(), "dm-") {
				t.Errorf("Snapshot leaked non-main message: %q", m.Text())
			}
		}
		if len(snap.TalkerMessages) != 4 {
			t.Errorf("Snapshot().TalkerMessages len = %d; want 4 (2 main turns)", len(snap.TalkerMessages))
		}
	})
}

func TestThreadIsolationFailuresCutStartAndOwnerLanguage(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	l := &ledger{
		log:     slog.New(slog.DiscardHandler),
		journal: j,
		wake:    make(chan struct{}, 1),
		state:   state{engine: engineName, ownerLanguage: "ru"},
	}

	// Non-main DM turn does not mark ownerSpoke or leak ownerLanguage.
	seqDM := add(t, j, input(t, "dm:1", inputData{
		Kind: kindMessage, Session: "dm:telegram:77", Channel: "telegram", Address: "77", User: "77",
		Message: user("hi from dm"),
	}))
	add(t, j, mustEvent(t, seqDM, turnStarted, noData{}))
	add(t, j, mustEvent(t, seqDM, modelReplied, repliedData{
		Message: assistant("hello dm"), Session: "sess-dm", Engine: engineName,
	}))
	add(t, j, mustEvent(t, seqDM, turnFinished, finishedData{}))
	add(t, j, mustEvent(t, seqDM, answerDelivered, noData{}))

	// Main turn establishes sess-main.
	seqMain := add(t, j, input(t, "m:1", inputData{
		Kind: kindMessage, Channel: "telegram", Address: "42", User: "42",
		Message: user("hi from main"),
	}))
	add(t, j, mustEvent(t, seqMain, turnStarted, noData{}))
	add(t, j, mustEvent(t, seqMain, modelReplied, repliedData{
		Message: assistant("hello main"), Session: "sess-main", Engine: engineName,
	}))
	add(t, j, mustEvent(t, seqMain, turnFinished, finishedData{}))
	add(t, j, mustEvent(t, seqMain, answerDelivered, noData{}))

	// Failed group turn clears only group session and does not set main untold.
	seqGroup := add(t, j, input(t, "g:1", inputData{
		Kind: kindMessage, Session: "group:telegram:-1001", Channel: "telegram", Address: "-1001", User: "77",
		Message: user("hi from group"),
	}))
	add(t, j, mustEvent(t, seqGroup, turnStarted, noData{}))
	add(t, j, mustEvent(t, seqGroup, turnFinished, finishedData{Error: "boom"}))
	add(t, j, mustEvent(t, seqGroup, answerDelivered, noData{}))

	if err := l.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if l.untold != 0 {
		t.Errorf("untold = %d; want 0 (non-main failure must not set main untold)", l.untold)
	}
	if l.mainThread().session != "sess-main" {
		t.Errorf("main session = %q; want sess-main", l.mainThread().session)
	}
	if l.thread("dm:telegram:77").session != "sess-dm" {
		t.Errorf("dm session = %q; want sess-dm", l.thread("dm:telegram:77").session)
	}
	if l.thread("group:telegram:-1001").session != "" {
		t.Errorf("group session = %q; want empty after failure", l.thread("group:telegram:-1001").session)
	}

	// Non-main DM turn alone would not mark ownerSpoke; verify on a fresh state with only DM + trigger.
	sLang := state{engine: engineName, ownerLanguage: "ru"}
	evDM := []journal.Event{
		{Seq: 1, Type: string(inputReceived), Origin: "dm:1", Data: mustMarshal(t, inputData{
			Kind: kindMessage, Session: "dm:telegram:77", Channel: "telegram", Address: "77", User: "77", Message: user("hey"),
		})},
		{Seq: 2, Turn: 1, Type: string(turnStarted), Data: json.RawMessage(`{}`)},
		{Seq: 3, Turn: 1, Type: string(modelReplied), Data: mustMarshal(t, repliedData{Message: assistant("yo"), Session: "s-dm", Engine: engineName})},
		{Seq: 4, Turn: 1, Type: string(turnFinished), Data: json.RawMessage(`{}`)},
		{Seq: 5, Turn: 1, Type: string(answerDelivered), Data: json.RawMessage(`{}`)},
		{Seq: 6, Type: string(inputReceived), Origin: "trigger:t1", Data: mustMarshal(t, inputData{
			Kind: kindTrigger, Channel: "telegram", Address: "42", User: "42", TriggerID: "t1", TriggerName: "n", Message: user("check"),
		})},
		{Seq: 7, Turn: 6, Type: string(turnStarted), Data: json.RawMessage(`{}`)},
	}
	if err := sLang.fold(evDM); err != nil {
		t.Fatal(err)
	}
	if sLang.ownerSpoke {
		t.Error("ownerSpoke = true after non-main DM turn; want false")
	}
	if got := sLang.request(6).Messages[0].Text(); !strings.Contains(got, "[owner language: ru]") {
		t.Errorf("main trigger after DM = %q; want [owner language: ru]", got)
	}

	// Switching engine clears sessions across all threads on replay.
	sSwitched := state{engine: "other-engine"}
	allEvents, err := j.Read(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := sSwitched.fold(allEvents); err != nil {
		t.Fatal(err)
	}
	if sSwitched.mainThread().session != "" || sSwitched.thread("dm:telegram:77").session != "" {
		t.Errorf("sessions after engine change: main=%q dm=%q; want both empty",
			sSwitched.mainThread().session, sSwitched.thread("dm:telegram:77").session)
	}

	// ActiveTasksSnapshot excludes non-main open turns.
	openNonMain := &turn{
		seq:   99,
		input: inputData{Kind: kindMessage, Session: "group:telegram:-1001", Channel: "telegram", Address: "-1001", User: "77", Message: user("secret group task")},
	}
	if active, _ := activeTasksSnapshot([]*turn{openNonMain}); len(active) != 0 {
		t.Errorf("activeTasksSnapshot included non-main turn: %v", active)
	}
}

func TestJoiningIsolatesSessionsAndDifferentGroupSpeakers(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		w := worksGroup()
		p.Engine = w
		a := started(t, p)

		// Active turn is in group:example:-1001 from user u1.
		if err := a.ledger.put(t.Context(), "g1", inputData{
			Kind: kindMessage, Session: "group:example:-1001", Channel: "example", Address: "-1001", User: "u1",
			Message: user("one"),
		}); err != nil {
			t.Fatal(err)
		}
		// 1. Different session ("main", even same channel) must NOT join.
		if err := a.ledger.put(t.Context(), "m1", inputData{
			Kind: kindMessage, Channel: "example", Address: "-1001", User: "u1",
			Message: user("from-main"),
		}); err != nil {
			t.Fatal(err)
		}
		// 2. Same session, different user (u2) must NOT join.
		if err := a.ledger.put(t.Context(), "g2", inputData{
			Kind: kindMessage, Session: "group:example:-1001", Channel: "example", Address: "-1001", User: "u2",
			Message: user("from-u2"),
		}); err != nil {
			t.Fatal(err)
		}
		// 3. Same session, same user (u1) DOES join.
		if err := a.ledger.put(t.Context(), "g3", inputData{
			Kind: kindMessage, Session: "group:example:-1001", Channel: "example", Address: "-1001", User: "u1",
			Message: user("from-u1-again"),
		}); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		ran := make(chan error, 1)
		go func() { ran <- a.Run(ctx) }()
		synctest.Wait()
		w.ends(nil)
		cancel()
		if err := <-ran; err != nil {
			t.Fatal(err)
		}

		if got := w.taken(); len(got) != 0 {
			t.Errorf("step took %q across mismatched session/user barriers; want nothing", got)
		}
		if got := ch.Calls(); !slices.Contains(got, "send -1001: after one") {
			t.Errorf("calls = %q; want send -1001: after one", got)
		}

		// Now verify same-session, same-user DOES join when immediately behind the active turn.
		ch2 := channeltest.New("example")
		p2 := parts(t, ch2.Approvals())
		w2 := worksGroup()
		p2.Engine = w2
		a2 := started(t, p2)

		if err := a2.ledger.put(t.Context(), "g1", inputData{
			Kind: kindMessage, Session: "group:example:-1001", Channel: "example", Address: "-1001", User: "u1",
			Message: user("one"),
		}); err != nil {
			t.Fatal(err)
		}
		if err := a2.ledger.put(t.Context(), "g2", inputData{
			Kind: kindMessage, Session: "group:example:-1001", Channel: "example", Address: "-1001", User: "u1",
			Message: user("two"),
		}); err != nil {
			t.Fatal(err)
		}

		ctx2, cancel2 := context.WithCancel(t.Context())
		ran2 := make(chan error, 1)
		go func() { ran2 <- a2.Run(ctx2) }()
		synctest.Wait()
		w2.ends(nil)
		cancel2()
		if err := <-ran2; err != nil {
			t.Fatal(err)
		}

		if got := w2.taken(); len(got) != 1 || !strings.Contains(got[0], "two") {
			t.Errorf("same-session same-user taken = %q; want [two]", got)
		}
		_ = channel.Inbound{}
	})
}

type topicDraftChannel struct {
	channel.Channel
	channel.Approvals
	channel.Choices
	channel.Drafts
	channel.MediaSender
	channel.RichActions
	channel.StickerSender
	channel.ReplySender
	channel.GroupLeaver
	onDraft func(address string, d channel.Draft)
}

func (c *topicDraftChannel) Draft(ctx context.Context, address string, id int64, d channel.Draft) {
	c.Drafts.Draft(ctx, address, id, d)
	if c.onDraft != nil {
		c.onDraft(address, d)
	}
}

// Pipeline: Group and DM sessions stay isolated from main across turns and compaction.
func TestPipelineGroupAndDMSessionsStayIsolatedFromMainAcrossTurnsAndCompaction(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("telegram")
		topicDrafted := make(chan struct{}, 4)
		wrapped := &topicDraftChannel{
			Channel:       ch,
			Approvals:     ch,
			Choices:       ch,
			Drafts:        ch,
			MediaSender:   ch,
			RichActions:   ch,
			StickerSender: ch,
			ReplySender:   ch,
			GroupLeaver:   ch,
			onDraft: func(address string, d channel.Draft) {
				if address == owner+"/topic/7" && d.Text == "topic partial" {
					select {
					case topicDrafted <- struct{}{}:
					default:
					}
				}
			},
		}
		ids, p := allowlistParts(t, wrapped)
		if err := ids.PutChat(t.Context(), identity.ChatPolicy{
			Channel: "telegram", Address: "-1001", Kind: identity.ChatKindGroup, Status: identity.ChatStatusAllowed, RequireMention: false,
		}); err != nil {
			t.Fatal(err)
		}

		var deleted int
		src := toolstest.New()
		src.Add(tools.Tool{Name: "bash", Description: "Run bash"}, func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "ok"}, nil
		})
		src.Add(tools.Tool{Name: "delete_note", Description: "Delete note", Consequences: true}, func(context.Context, json.RawMessage) (tools.Result, error) {
			deleted++
			return tools.Result{Content: "deleted"}, nil
		})
		chatAction, err := NewChatAction(1024)
		if err != nil {
			t.Fatal(err)
		}
		p.ChatTools = []tools.Tool{chatAction}
		src.Add(chatAction, chatAction.Call)
		p.Gate = approval.NewGate(src)

		var groupReq, topicReq, topicPostApprovalReq engine.Request
		var groupToolNames, topicToolNames []string
		step := 0
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			step++
			list, listErr := req.Tools.List(ctx)
			if listErr != nil {
				return engine.Reply{}, listErr
			}
			names := make([]string, 0, len(list))
			for _, tl := range list {
				names = append(names, tl.Name)
			}
			switch step {
			case 1:
				if _, callErr := req.Tools.Call(ctx, "delete_note", json.RawMessage(`{}`)); callErr != nil {
					return engine.Reply{}, callErr
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Confirm main?")}, nil
			case 2:
				groupReq, groupToolNames = req, names
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Group ok"), Session: "s-grp"}, nil
			case 3:
				topicReq, topicToolNames = req, names
				if req.Watch != nil {
					req.Watch(written("", "topic partial"))
					select {
					case <-topicDrafted:
					case <-ctx.Done():
						return engine.Reply{}, ctx.Err()
					}
				}
				if _, callErr := req.Tools.Call(ctx, "delete_note", json.RawMessage(`{}`)); callErr != nil {
					return engine.Reply{}, callErr
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Confirm topic?")}, nil
			default:
				topicPostApprovalReq = req
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Topic approved done"), Session: "s-topic"}, nil
			}
		})

		a := started(t, p)
		ctx, cancel := context.WithCancel(t.Context())
		ran := make(chan error, 1)
		go func() { ran <- a.Run(ctx) }()
		synctest.Wait()

		// 1. Main turn requests an approval (left open).
		say(t, ch, channel.Inbound{ID: "m1", Sender: owner, Address: owner, Text: "delete in main"})
		// 2. Zero-text topic metadata update in private bot DM topic 4242/topic/7 returns nil at 0 tokens and indexes policy.
		say(t, ch, channel.Inbound{ID: "t-meta", Sender: owner, Address: owner + "/topic/7", ParentAddress: owner, ChatKind: "private", ChatTitle: "Work"})
		// 3. Group message arrives while main approval is open: must NOT cancel main approval.
		say(t, ch, channel.Inbound{ID: "g1", Sender: "77", SenderName: "Alice", Address: "-1001", MessageID: "51", ChatKind: "group", Text: "hello group"})
		// 4. Owner speaks in private bot DM topic 4242/topic/7: gets owner tools, native draft, isolated context, and requests approval.
		say(t, ch, channel.Inbound{ID: "t1", Sender: owner, Address: owner + "/topic/7", ParentAddress: owner, ChatKind: "private", ChatTitle: "Work", Text: "delete in topic"})

		pending := a.ledger.pending()
		if len(pending) != 2 {
			t.Fatalf("pending approvals = %+v; want 2 (main + topic)", pending)
		}
		topicApprovalID := pending[1].ID
		// 5. Pressing Approve in default DM resumes topic:telegram:4242/topic/7 and delivers back to 4242/topic/7.
		say(t, ch, channel.Inbound{ID: "p-topic", Sender: owner, Address: owner, Press: channel.ApprovalPress{ID: topicApprovalID, Approved: true}})

		cancel()
		if err := <-ran; err != nil {
			t.Fatal(err)
		}

		// Main approval must still be pending (neither group nor topic cancelled it).
		if remaining := a.ledger.pending(); len(remaining) != 1 || remaining[0].ID != pending[0].ID {
			t.Fatalf("remaining pending = %+v; want only main approval %q", remaining, pending[0].ID)
		}
		if deleted != 1 {
			t.Fatalf("deleted = %d; want 1", deleted)
		}
		topicPol, ok, err := ids.ResolveChat(t.Context(), "telegram", owner+"/topic/7")
		if err != nil || !ok || topicPol.ParentAddress != owner || topicPol.Kind != identity.ChatKindDM || topicPol.Title != "Work" {
			t.Fatalf("topic policy = (%+v, %v, %v); want allowed DM with ParentAddress=%s Title=Work", topicPol, ok, err, owner)
		}
		if slices.Contains(groupToolNames, "bash") || !slices.Equal(groupToolNames, []string{"chat_action"}) {
			t.Errorf("group tools = %v; want [chat_action] only", groupToolNames)
		}
		if !slices.Contains(topicToolNames, "bash") || !slices.Contains(topicToolNames, "delete_note") {
			t.Errorf("topic tools = %v; want full owner tools", topicToolNames)
		}
		for _, m := range append(slices.Clone(topicReq.Messages), topicPostApprovalReq.Messages...) {
			if strings.Contains(m.Text(), "main") || strings.Contains(m.Text(), "hello group") {
				t.Errorf("topic context leaked another session: %q", m.Text())
			}
		}
		for _, m := range groupReq.Messages {
			if strings.Contains(m.Text(), "main") || strings.Contains(m.Text(), "topic") {
				t.Errorf("group context leaked another session: %q", m.Text())
			}
		}
		if got := topicReq.Messages[0].Text(); !strings.Contains(got, `[topic: "Work"]`) || strings.Contains(got, "non-owner") || strings.Contains(got, "quarantined") {
			t.Errorf("topic message = %q; want [topic: \"Work\"] without non-owner/quarantined tags", got)
		}
		calls := ch.Calls()
		if !slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "draft "+owner+"/topic/7 ") }) {
			t.Errorf("calls = %q; want native draft in owner topic %s/topic/7", calls, owner)
		}
		if !slices.Contains(calls, "send "+owner+"/topic/7: Confirm topic?") || !slices.Contains(calls, "send "+owner+"/topic/7: Topic approved done") {
			t.Errorf("calls = %q; want topic answers delivered to %s/topic/7", calls, owner)
		}
		snap := a.Snapshot()
		if snap == nil || len(snap.TalkerMessages) != 2 {
			t.Fatalf("Snapshot().TalkerMessages = %+v; want 2 messages (1 main turn)", snap)
		}
		for _, m := range snap.TalkerMessages {
			if strings.Contains(m.Text(), "topic") || strings.Contains(m.Text(), "group") {
				t.Errorf("Snapshot().TalkerMessages leaked non-main message: %q", m.Text())
			}
		}
	})
}

func worksGroup() *working {
	w := &working{finish: make(chan error)}
	w.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		text := req.Messages[len(req.Messages)-1].Text()
		if !strings.HasSuffix(strings.TrimSuffix(text, `"`), "one") {
			return enginetest.Answer("after "+text)(ctx, req)
		}
		var took []string
		for {
			select {
			case m := <-req.Joining:
				took = append(took, m.Text())
				w.mu.Lock()
				w.took = append(w.took, m.Text())
				w.mu.Unlock()
			case err := <-w.finish:
				if err != nil {
					return engine.Reply{}, err
				}
				reply, err := enginetest.Answer(strings.Join(append([]string{"after one"}, took...), " and "))(ctx, req)
				reply.Joined, reply.Session = len(took), "kept"
				return reply, err
			case <-ctx.Done():
				return engine.Reply{}, ctx.Err()
			}
		}
	})
	return w
}
