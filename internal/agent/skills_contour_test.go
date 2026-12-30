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

		extSrc := toolstest.New()
		for _, name := range []string{"skill_list", "skill_read", "ext_fetch"} {
			extSrc.Add(tools.Tool{Name: name, Description: name}, noop)
		}
		extSrc.Add(chatAction, chatAction.Call)
		p.ExternalGate = approval.NewGate(extSrc)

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
		// 3) Group kindTrigger in allowlisted group topic ("group:telegram:-1001/topic/77").
		if err := a.Trigger(ctx, "trigger:skills-1:100", TriggerInput{
			ID: "skills-1", Name: "digest", Channel: "telegram", Address: "-1001/topic/77", Prompt: "run skill",
		}); err != nil {
			t.Fatalf("Trigger() = %v", err)
		}
		synctest.Wait()
		// 4) Group participant kindMessage in allowlisted group topic ("group:telegram:-1001/topic/77").
		say(t, ch, channel.Inbound{
			ID: "g1", Sender: "77", SenderName: "Alice", Address: "-1001/topic/77", ParentAddress: "-1001",
			MessageID: "901", ChatKind: "group", ChatTitle: "Club / Digest", Addressed: true, Text: "participant msg",
		})

		cancel()
		if err := <-ran; err != nil {
			t.Fatal(err)
		}

		if len(captured) != 4 {
			t.Fatalf("captured %d turns; want 4", len(captured))
		}
		if !strings.Contains(captured[1].session, `[topic: "Work"]`) {
			t.Errorf("turn 1 prompt = %q; want [topic: \"Work\"]", captured[1].session)
		}
		if !strings.Contains(captured[2].session, "[session: group:telegram:-1001/topic/77") {
			t.Errorf("turn 2 prompt = %q; want [session: group:telegram:-1001/topic/77", captured[2].session)
		}
		if !strings.Contains(captured[3].session, "[session: group:telegram:-1001/topic/77") {
			t.Errorf("turn 3 prompt = %q; want [session: group:telegram:-1001/topic/77", captured[3].session)
		}
		inputs := data(t, p.Journal, inputReceived)[1:]
		if len(inputs) != 4 || !strings.Contains(inputs[1], `"session":"topic:telegram:42/topic/7"`) {
			t.Fatalf("journal inputs = %s; want topic:telegram:42/topic/7 on turn 1", inputs)
		}

		for i := range 2 {
			for _, want := range []string{"skill_save", "skill_list", "skill_read", "skill_delete", "bash", "journal"} {
				if !slices.Contains(captured[i].tools, want) {
					t.Errorf("owner turn %d missing %q in %v", i, want, captured[i].tools)
				}
			}
		}

		trigTools := captured[2].tools
		for _, want := range []string{"skill_list", "skill_read", "chat_action", "ext_fetch"} {
			if !slices.Contains(trigTools, want) {
				t.Errorf("group trigger turn missing %q in %v", want, trigTools)
			}
		}
		for _, forbidden := range []string{"skill_save", "skill_delete", "bash", "journal"} {
			if slices.Contains(trigTools, forbidden) {
				t.Errorf("group trigger turn exposed forbidden tool %q in %v", forbidden, trigTools)
			}
		}

		partTools := captured[3].tools
		if !slices.Equal(partTools, []string{"chat_action"}) {
			t.Errorf("participant turn tools = %v; want [chat_action] only", partTools)
		}
	})
}
