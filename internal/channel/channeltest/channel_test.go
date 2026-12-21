package channeltest_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
)

func TestReceiveHandsEveryMessageUntilTheCallbackFails(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		refused := errors.New("refused")
		var accepted []string
		received := make(chan error, 1)
		go func() {
			received <- ch.Receive(t.Context(), func(_ context.Context, m channel.Inbound) error {
				accepted = append(accepted, m.ID)
				if m.ID == "2" {
					return refused
				}
				return nil
			})
		}()

		first, second := ch.Hand(channel.Inbound{ID: "1"}), ch.Hand(channel.Inbound{ID: "2"})

		if err := <-received; first != nil || !errors.Is(second, refused) || !errors.Is(err, refused) || len(accepted) != 2 {
			t.Fatalf("Hand returned %v and %v and Receive %v after %v, want the second refused and Receive ended by it", first, second, err, accepted)
		}
	})
}
