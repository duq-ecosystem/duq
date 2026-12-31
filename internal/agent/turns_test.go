package agent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// An empty answer still fails the turn.
// Pipeline: Engine reports an answer without text.
// Tool permission is rejected.
func TestAnAnswerWithoutTextFailsItsTurnAndTheNextMessageIsAnswered(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, answer string }{
		{name: "no_text", answer: ""},
		// Pipeline: An answer of white space fails the turn.
		{name: "white_space", answer: " \n\t"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, p := example(t)
				p.Engine = replying(func(text string) (string, dialog.Usage, error) {
					if strings.HasSuffix(text, "first") {
						return c.answer, dialog.Usage{}, nil
					}
					return "after " + text, dialog.Usage{}, nil
				})

				talk(t, ch, p, "first", "second")

				want := []string{`send 4242: Turn failed: the engine returned no text\.`, "send 4242: after [channel: example, modality: text]\nsecond"}
				if got := ch.Calls(); !slices.Equal(got, want) {
					t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
				}
			})
		})
	}
}

// Empty summary fails the turn.
func TestASummaryWithoutTextFailsTheTurnAndCompactsNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) {
			if text == compaction {
				return "", dialog.Usage{}, nil
			}
			return "after " + text, dialog.Usage{}, nil
		})
		p.Engine = eng
		p.Fits = holds(2)

		talk(t, ch, p, "first", "hello")

		want := []string{"send 4242: after [channel: example, modality: text]\nfirst", `send 4242: Turn failed: context compaction failed: the engine returned no text\.`}
		if got := ch.Calls(); !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if got := data(t, p.Journal, contextCompacted); len(got) != 0 || len(eng.Requests()) != 2 {
			t.Errorf("the journal holds the compactions %s and the engine was asked %d times; want no compaction and 2 calls", got, len(eng.Requests()))
		}
	})
}

func TestExtraToolProviderAndMessageDeleterRichDetection(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	mem := channeltest.New("mem")
	for name, ch := range map[string]channel.Channel{
		"rich": struct {
			channel.Channel
			channel.RichActions
		}{mem, mem},
		"sticker": struct {
			channel.Channel
			channel.StickerSender
		}{mem, mem},
		"reply": struct {
			channel.Channel
			channel.ReplySender
		}{mem, mem},
		"deleter": struct {
			channel.Channel
			channel.MessageDeleter
		}{mem, mem},
	} {
		if !isRichChannel(ch) {
			t.Errorf("isRichChannel(%s-only) = false; want true", name)
		}
		rctx := withRichTarget(ctx, ch, "42", true, nil)
		if _, ok := rctx.Value(richTargetKey{}).(richTarget); !ok {
			t.Errorf("withRichTarget(%s-only) did not attach richTarget", name)
		}
	}
	plainCtx := withRichTarget(ctx, mem.Plain(), "42", true, nil)
	if _, ok := plainCtx.Value(richTargetKey{}).(richTarget); ok {
		t.Error("withRichTarget(plain) unexpectedly attached richTarget")
	}

	j := &joining{
		ledger:   &ledger{},
		turn:     &turn{input: inputData{Kind: kindMessage, Session: "group:telegram:-1001", Channel: "telegram", Address: "-1001", User: "owner", ByOwner: true}},
		fits:     func(engine.Request) bool { return true },
		messages: make(chan dialog.Message, 1),
	}
	spoofed := &turn{input: inputData{Kind: kindMessage, Session: "group:telegram:-1001", Channel: "telegram", Address: "-1001", User: "owner", ByOwner: false}}
	if j.offered(ctx, spoofed) {
		t.Error("joining.offered accepted non-owner message into owner turn despite ByOwner mismatch")
	}

	boom := errors.New("list failed")
	extra := tools.Tool{
		Name: "configure_this_chat",
		Call: func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "configured"}, nil
		},
	}

	errProv := extraToolProvider{
		base:  tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return nil, boom }),
		extra: extra,
	}
	if _, err := errProv.List(ctx); !errors.Is(err, boom) {
		t.Errorf("errProv.List = %v; want %v", err, boom)
	}

	dupProv := extraToolProvider{
		base: tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) {
			return []tools.Tool{
				{Name: "bash", Call: func(context.Context, json.RawMessage) (tools.Result, error) {
					return tools.Result{Content: "ran"}, nil
				}},
				{Name: "configure_this_chat"},
			}, nil
		}),
		extra: extra,
	}
	if list, err := dupProv.List(ctx); err != nil || len(list) != 2 {
		t.Errorf("dupProv.List = %+v, %v; want 2 deduplicated tools", list, err)
	}
	if res, err := dupProv.Call(ctx, "configure_this_chat", nil); err != nil || res.Content != "configured" {
		t.Errorf("dupProv.Call(extra) = %+v, %v; want configured", res, err)
	}
	if res, err := dupProv.Call(ctx, "bash", nil); err != nil || res.Content != "ran" {
		t.Errorf("dupProv.Call(base) = %+v, %v; want ran", res, err)
	}
}
