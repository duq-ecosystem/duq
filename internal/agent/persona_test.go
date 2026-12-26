package agent

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/persona"
	"github.com/duq-ecosystem/duq/internal/speech/speechtest"
)

// Pipeline: Compaction instruction enforces four epistemic anchors within its byte budget.
func TestPipelineCompactionInstructionEnforcesFourEpistemicAnchorsWithinItsByteBudget(t *testing.T) {
	t.Parallel()

	if len(compaction) == 0 || len(compaction) > 1100 {
		t.Errorf("len(compaction) = %d; want 1..1100", len(compaction))
	}
	for _, anchor := range []string{
		"Verified Facts & Refuted Premises",
		"Decisions & Owner Overrides",
		"Owner Preferences & Constraints",
		"Open Work",
	} {
		if !strings.Contains(compaction, anchor) {
			t.Errorf("compaction instruction missing anchor %q:\n%s", anchor, compaction)
		}
	}
}

// Pipeline: System text stays byte-identical across turns, compactions, and active background tasks.
func TestPipelineSystemTextStaysByteIdenticalAcrossTurnsCompactionsAndActiveBackgroundTasks(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		ids := identitytest.New()
		if err := ids.PairOwner(t.Context(), identity.Account{Channel: "example", ExternalID: owner, Address: owner}); err != nil {
			t.Fatal(err)
		}
		if err := ids.SetLanguage(t.Context(), "owner", "en"); err != nil {
			t.Fatal(err)
		}

		blockThird := make(chan struct{})
		calls := 0
		eng := enginetest.New(func(_ context.Context, _ engine.Request) (engine.Reply, error) {
			calls++
			if calls == 4 {
				<-blockThird
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
		})

		p := parts(t, ch.Approvals())
		p.Identity = ids
		p.Journal = journaltest.New()
		p.Engine = eng
		p.Speech = speechtest.New()
		p.KeepTurns = 0
		p.Fits = func(req engine.Request) bool {
			return len(req.Messages) <= 3
		}

		wantCompiled := persona.Compile(persona.Capabilities{
			Channels: []string{"example"},
			Speech:   true,
		}, persona.Marks{
			Silence:       silence,
			Command:       commandMark,
			Unanswered:    unansweredMark,
			Notice:        noticeMark,
			OwnerLanguage: "owner language: ",
		})

		a, err := New(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- a.Run(ctx) }()
		synctest.Wait()

		// Owner sends a turn updating language to "ru", then another turn triggering compaction and blocking mid-step.
		in1 := message("1", "первый")
		in1.Language = "ru"
		if err := ch.Hand(in1); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()

		in2 := message("2", "второй")
		in2.Language = "ru"
		if err := ch.Hand(in2); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()

		snap := a.Snapshot()
		if snap == nil {
			t.Fatal("Snapshot() = nil; want non-nil")
		}
		if snap.TalkerSystem != wantCompiled.Talker {
			t.Errorf("Snapshot().TalkerSystem = %q; want Compiled.Talker %q", snap.TalkerSystem, wantCompiled.Talker)
		}
		if snap.OwnerLanguage != "ru" {
			t.Errorf("Snapshot().OwnerLanguage = %q; want ru", snap.OwnerLanguage)
		}
		if len(snap.ActiveTasks) == 0 {
			t.Errorf("Snapshot().ActiveTasks = empty while turn 2 is running; want active task recorded")
		}

		close(blockThird)
		synctest.Wait()
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}

		reqs := eng.Requests()
		if len(reqs) < 4 {
			t.Fatalf("len(reqs) = %d; want >= 4 (greeting, turn 1, compaction, turn 2)", len(reqs))
		}
		for i, r := range reqs {
			if r.System != wantCompiled.Agent {
				t.Errorf("request[%d].System differs from Compiled.Agent", i)
			}
		}
	})
}

// Pipeline: Greeting and notice carry the owner's stored language without changing System.
func TestPipelineGreetingAndNoticeCarryTheOwnersStoredLanguageWithoutChangingSystem(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		runWithLang := func(lang string) []engine.Request {
			ch := channeltest.New("example")
			ids := identitytest.New()
			if err := ids.PairOwner(t.Context(), identity.Account{Channel: "example", ExternalID: owner, Address: owner}); err != nil {
				t.Fatal(err)
			}
			if lang != "" {
				if err := ids.SetLanguage(t.Context(), "owner", lang); err != nil {
					t.Fatal(err)
				}
			}
			eng := enginetest.New(enginetest.Answer("привет"))
			p := parts(t, ch.Approvals())
			p.Identity = ids
			p.Journal = journaltest.New()
			p.Engine = eng
			p.Version = current

			a, err := New(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() { done <- a.Run(ctx) }()
			synctest.Wait()

			if err := a.Notify(t.Context(), "Connector signed in."); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()

			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			return eng.Requests()
		}

		ruReqs := runWithLang("ru")
		emptyReqs := runWithLang("")
		if len(ruReqs) != 2 || len(emptyReqs) != 2 {
			t.Fatalf("got %d ru requests and %d empty requests; want 2 each", len(ruReqs), len(emptyReqs))
		}
		for i := range 2 {
			if ruReqs[i].System != emptyReqs[i].System {
				t.Errorf("request[%d].System differs when owner language is set", i)
			}
			last := ruReqs[i].Messages[len(ruReqs[i].Messages)-1].Text()
			if !strings.HasPrefix(last, "[owner language: ru]\n") {
				t.Errorf("ru request[%d] last message = %q; want [owner language: ru] prefix", i, last)
			}
		}
		_ = channel.Inbound{}
	})
}

// Pipeline: Owner conversation history suppresses client UI language tag on later notices.
func TestPipelineOwnerConversationHistorySuppressesClientUILanguageTagOnLaterNotices(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		ids := identitytest.New()
		if err := ids.PairOwner(t.Context(), identity.Account{Channel: "example", ExternalID: owner, Address: owner}); err != nil {
			t.Fatal(err)
		}
		if err := ids.SetLanguage(t.Context(), "owner", "en"); err != nil {
			t.Fatal(err)
		}

		eng := enginetest.New(enginetest.Answer("Принято."))
		p := parts(t, ch.Approvals())
		p.Identity = ids
		p.Journal = journaltest.New()
		p.Engine = eng
		p.Version = current

		a, err := New(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- a.Run(ctx) }()
		synctest.Wait()

		// Owner sends a Russian message from an English-UI client (Language: "en").
		in := message("m1", "Привет, работаем по-русски.")
		in.Language = "en"
		if err := ch.Hand(in); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()

		// Subsequent core notice must omit [owner language: en] so Russian history governs.
		if err := a.Notify(t.Context(), "Connector signed in."); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()

		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}

		reqs := eng.Requests()
		if len(reqs) != 3 {
			t.Fatalf("len(reqs) = %d; want 3 (greeting, owner message, notice)", len(reqs))
		}
		if first := reqs[0].Messages[len(reqs[0].Messages)-1].Text(); !strings.HasPrefix(first, "[owner language: en]\n") {
			t.Errorf("pre-conversation greeting = %q; want [owner language: en] fallback", first)
		}
		noticeText := reqs[2].Messages[len(reqs[2].Messages)-1].Text()
		if strings.Contains(noticeText, "[owner language:") {
			t.Errorf("post-conversation notice = %q; want no [owner language: ...] header once owner history exists", noticeText)
		}
		if reqs[0].System != reqs[2].System {
			t.Errorf("System mutated between greeting and notice")
		}
	})
}
