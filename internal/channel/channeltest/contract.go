package channeltest

import (
	"context"
	"errors"
	"reflect"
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

// scenarios returns the cases of the contract a channel as c has.
func scenarios(channel.Channel) []scenario {
	return []scenario{
		{name: "an_arrival_is_handed_over_with_every_field", run: arrivals},
		{name: "an_error_of_accept_ends_Receive_with_that_error", run: refusedArrival},
		{name: "Receive_whose_context_ends_returns_the_contexts_error", run: endedContext},
	}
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
