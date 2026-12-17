package native

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	var resp completionResponse
	if err := json.Unmarshal([]byte(`{"choices":[{"message":{"content":"pong"},"finish_reason":"stop"}]}`), &resp); err != nil {
		t.Fatal(err)
	}
	if _, err := resp.reply(); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("reply returned %v, want %v", err, engine.ErrNoUsage)
	}
}

// unreachable returns the configuration of a provider whose address is a port nothing listens on, so that a check of
// a key fails at once.
func unreachable(t *testing.T) engine.Config {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return engine.Config{URL: "http://" + addr, Timeout: time.Minute}
}

// answers is a sign-in dialogue in which the owner sends the given answers in order.
type answers struct {
	given []string
	asked []string
}

func (a *answers) Link(context.Context, string, string) error {
	return errors.New("the native sign-in shows no link")
}

func (a *answers) Ask(_ context.Context, question string) (string, error) {
	a.asked = append(a.asked, question)
	answer := a.given[0]
	a.given = a.given[1:]
	return answer, nil
}

func TestTheSignInAsksForTheKeyAndChecksIt(t *testing.T) {
	d := &answers{given: []string{"sk-sent"}}
	err := Login(t.Context(), unreachable(t), d)
	if want := []string{"Send the API key of the model provider."}; !slices.Equal(d.asked, want) {
		t.Fatalf("the sign-in asked %q, want %q", d.asked, want)
	}
	var dial *net.OpError
	if !errors.As(err, &dial) {
		t.Fatalf("Login returned %v, want the failure of asking the unreachable provider about the key", err)
	}
}
