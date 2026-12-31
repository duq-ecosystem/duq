package agent

import (
	"context"
	"encoding/json"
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
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// Pipeline: Group triggers access read-only skill tools while participant turns keep ChatTools quarantine
func TestPipelineGroupTriggersAccessReadOnlySkillToolsWhileParticipantTurnsKeepChatToolsQuarantine(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const topicOwner = "42"
		ch := channeltest.New("telegram")
		richCh := groupRichDraftChoicesChannel{ch}.richView()
		ids := identitytest.New()
		if err := ids.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: topicOwner, Address: topicOwner}); err != nil {
			t.Fatal(err)
		}
		for _, pol := range []identity.ChatPolicy{
			{Channel: "telegram", Address: "-1001", Kind: identity.ChatKindGroup, Status: identity.ChatStatusAllowed, Title: "Club", RequireMention: false},
			{Channel: "telegram", Address: "-1001/topic/77", ParentAddress: "-1001", Kind: identity.ChatKindGroup, Status: identity.ChatStatusAllowed, Title: "Club / Digest", RequireMention: false},
		} {
			if err := ids.PutChat(t.Context(), pol); err != nil {
				t.Fatal(err)
			}
		}

		p := parts(t, richCh)
		p.Identity = ids
		p.Allowlist = ids
		p.Journal = journaltest.New()
		greet(t, p.Journal, current.Name)

		chatAction, err := NewChatAction(1024)
		if err != nil {
			t.Fatal(err)
		}
		p.ChatTools = []tools.Tool{chatAction}

		noop := func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "ok"}, nil
		}
		ownerSrc := toolstest.New()
		for _, name := range []string{"skill_save", "skill_list", "skill_read", "skill_delete", "bash", "journal", "ext_fetch"} {
			ownerSrc.Add(tools.Tool{Name: name, Description: name}, noop)
		}
		ownerSrc.Add(chatAction, chatAction.Call)
		p.Gate = approval.NewGate(ownerSrc)

		type capturedTurn struct {
			session string
			tools   []string
		}
		var captured []capturedTurn
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			list, listErr := req.Tools.List(ctx)
			if listErr != nil {
				return engine.Reply{}, listErr
			}
			names := make([]string, 0, len(list))
			for _, tl := range list {
				names = append(names, tl.Name)
			}
			var session string
			if len(req.Messages) > 0 {
				session = req.Messages[len(req.Messages)-1].Text()
			}
			captured = append(captured, capturedTurn{session: session, tools: names})
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
		})

		a := started(t, p)
		ctx, cancel := context.WithCancel(t.Context())
		ran := make(chan error, 1)
		go func() { ran <- a.Run(ctx) }()
		synctest.Wait()

		// 1) Owner flat DM ("main").
		say(t, ch, channel.Inbound{ID: "m1", Sender: topicOwner, Address: topicOwner, Text: "owner main"})
		// 2) Owner private bot DM topic ("topic:telegram:42/topic/7").
		say(t, ch, channel.Inbound{
			ID: "m2", Sender: topicOwner, Address: topicOwner + "/topic/7", ParentAddress: topicOwner,
			ChatKind: "private", ChatTitle: "Work", Text: "owner topic",
		})
		// 3) Owner live message in allowlisted group topic ("group:telegram:-1001/topic/77").
		say(t, ch, channel.Inbound{
			ID: "g-owner", Sender: topicOwner, SenderName: "Danny", Address: "-1001/topic/77", ParentAddress: "-1001",
			MessageID: "900", ChatKind: "group", ChatTitle: "Club / Digest", Addressed: true, Text: "owner topic msg",
		})
		// 4) Group kindTrigger in allowlisted group topic ("group:telegram:-1001/topic/77").
		if err := a.Trigger(ctx, "trigger:skills-1:100", TriggerInput{
			ID: "skills-1", Name: "digest", Channel: "telegram", Address: "-1001/topic/77", Prompt: "run skill",
		}); err != nil {
			t.Fatalf("Trigger() = %v", err)
		}
		synctest.Wait()
		// 5) Group non-owner participant kindMessage in allowlisted group topic ("group:telegram:-1001/topic/77").
		say(t, ch, channel.Inbound{
			ID: "g1", Sender: "77", SenderName: "Alice", Address: "-1001/topic/77", ParentAddress: "-1001",
			MessageID: "901", ChatKind: "group", ChatTitle: "Club / Digest", Addressed: true, Text: "participant msg",
		})

		cancel()
		if err := <-ran; err != nil {
			t.Fatal(err)
		}

		if len(captured) != 5 {
			t.Fatalf("captured %d turns; want 5", len(captured))
		}
		if !strings.Contains(captured[1].session, `[topic: "Work"]`) {
			t.Errorf("turn 1 prompt = %q; want [topic: \"Work\"]", captured[1].session)
		}
		for _, idx := range []int{2, 3, 4} {
			if !strings.Contains(captured[idx].session, "[session: group:telegram:-1001/topic/77") {
				t.Errorf("turn %d prompt = %q; want [session: group:telegram:-1001/topic/77", idx, captured[idx].session)
			}
		}
		inputs := data(t, p.Journal, inputReceived)[1:]
		if len(inputs) != 5 || !strings.Contains(inputs[1], `"session":"topic:telegram:42/topic/7"`) {
			t.Fatalf("journal inputs = %s; want topic:telegram:42/topic/7 on turn 1", inputs)
		}

		for i := range 4 {
			for _, want := range []string{"skill_save", "skill_list", "skill_read", "skill_delete", "bash", "journal", "ext_fetch", "chat_action"} {
				if !slices.Contains(captured[i].tools, want) {
					t.Errorf("owner/trigger turn %d missing %q in %v", i, want, captured[i].tools)
				}
			}
		}
		if slices.Contains(captured[0].tools, "configure_this_chat") || slices.Contains(captured[1].tools, "configure_this_chat") {
			t.Errorf("private owner turns unexpectedly exposed configure_this_chat: %v / %v", captured[0].tools, captured[1].tools)
		}
		if !slices.Contains(captured[2].tools, "configure_this_chat") || !slices.Contains(captured[3].tools, "configure_this_chat") {
			t.Errorf("group owner/trigger turns missing configure_this_chat: %v / %v", captured[2].tools, captured[3].tools)
		}

		partTools := captured[4].tools
		if !slices.Equal(partTools, []string{"chat_action"}) {
			t.Errorf("participant turn tools = %v; want [chat_action] only", partTools)
		}
	})
}
