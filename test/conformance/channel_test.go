package conformance

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/telegram"
	telegramdouble "github.com/duq-ecosystem/duq/test/doubles/telegram"
)

// channelHarness is a channel adapter built against the double of its platform.
type channelHarness struct {
	channel channel.Channel
	// owner is the place the platform delivers a message to the owner in.
	owner string
	// deliver makes the platform deliver a text message of the owner and returns the place it was delivered in.
	deliver func(text string) (place string)
	// sent returns the place and the text of the next message the platform records.
	sent func() (place, text string)
}

// placeholder has the format of a bot token; the Telegram double accepts any.
const placeholder = "1:test-token-test-token-test-token-te"

// channelHarnesses maps a channel adapter name to the construction of its harness.
var channelHarnesses = map[string]func(t *testing.T) channelHarness{
	"telegram": func(t *testing.T) channelHarness {
		const owner = 4242
		double := telegramdouble.Start(t, "127.0.0.1:0")
		ch, err := telegram.New(telegram.Config{
			Token:       placeholder,
			APIURL:      double.URL(),
			Owner:       owner,
			PollTimeout: 50,
		}, slog.New(slog.NewTextHandler(t.Output(), nil)))
		if err != nil {
			t.Fatal(err)
		}
		return channelHarness{
			channel: ch,
			owner:   strconv.Itoa(owner),
			deliver: func(text string) string {
				double.Add(telegramdouble.Text(owner, owner, "private", text))
				return strconv.Itoa(owner)
			},
			sent: func() (string, string) {
				msg := <-double.Sent()
				return strconv.FormatInt(msg.ChatID, 10), msg.Text
			},
		}
	},
}

// eachChannel runs scenario once per channel adapter, as a subtest named after the adapter.
func eachChannel(t *testing.T, scenario func(t *testing.T, h channelHarness)) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(channelHarnesses)) {
		t.Run(name, func(t *testing.T) { scenario(t, channelHarnesses[name](t)) })
	}
}

// receive runs Receive until it hands over one message, which accept answers with result, and returns the message
// and the error Receive ended with.
func receive(t *testing.T, ch channel.Channel, result error) (channel.Inbound, error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var got channel.Inbound
	err := ch.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
		got = in
		cancel()
		return result
	})
	return got, err
}

func TestChannelHandsOverAnInboundMessage(t *testing.T) {
	eachChannel(t, func(t *testing.T, h channelHarness) {
		h.deliver("hello")
		in, err := receive(t, h.channel, nil)
		if err != nil {
			t.Fatal(err)
		}
		if in.Text != "hello" || in.ID == "" || in.Address == "" {
			t.Errorf("handed over %+v, want the text hello, an identifier and an address", in)
		}
	})
}

func TestChannelOffersAgainAMessageThatWasNotAccepted(t *testing.T) {
	eachChannel(t, func(t *testing.T, h channelHarness) {
		h.deliver("hello")
		refusal := errors.New("refused")
		first, err := receive(t, h.channel, refusal)
		if !errors.Is(err, refusal) {
			t.Fatalf("receiving ended with %v, want %v", err, refusal)
		}
		again, err := receive(t, h.channel, nil)
		if err != nil {
			t.Fatal(err)
		}
		if again.ID != first.ID || again.Text != "hello" {
			t.Errorf("handed over %+v again, want the identifier %q and the text hello", again, first.ID)
		}
	})
}

func TestChannelSendsATextToAnAddress(t *testing.T) {
	eachChannel(t, func(t *testing.T, h channelHarness) {
		place := h.deliver("hello")
		in, err := receive(t, h.channel, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.channel.Send(t.Context(), in.Address, "hi"); err != nil {
			t.Fatal(err)
		}
		if gotPlace, text := h.sent(); gotPlace != place || text != "hi" {
			t.Errorf("the platform recorded %q in %s, want %q in %s", text, gotPlace, "hi", place)
		}
	})
}

func TestChannelNamesTheAddressOfItsOwner(t *testing.T) {
	eachChannel(t, func(t *testing.T, h channelHarness) {
		if err := h.channel.Send(t.Context(), h.channel.Owner(), "hi"); err != nil {
			t.Fatal(err)
		}
		if place, text := h.sent(); place != h.owner || text != "hi" {
			t.Errorf("the platform recorded %q in %s, want %q in %s", text, place, "hi", h.owner)
		}
	})
}
