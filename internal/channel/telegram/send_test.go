package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestPipelineAnAddressThatIsNotAChatIdentifierIsRefusedWithoutACall(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, named string
		call        func(c *Channel) error
	}{
		{name: "Send", named: "abc", call: func(c *Channel) error {
			_, err := c.Send(t.Context(), "abc", "Hi", 0)
			return err
		}},
		{name: "SendChoices", named: "abc", call: func(c *Channel) error {
			return c.SendChoices(t.Context(), "abc", "Hi", []channel.Choice{{ID: "engine:claude", Label: "claude"}})
		}},
		{name: "SendApproval", named: "abc", call: func(c *Channel) error {
			_, err := c.SendApproval(t.Context(), "abc", channel.ApprovalCard{ID: "1-1", Tool: "x"})
			return err
		}},
		{name: "ResolveApproval", named: "abc", call: func(c *Channel) error { return c.ResolveApproval(t.Context(), "abc", "99") }},
		{name: "resolve_approval_of_a_message_that_is_not_a_number", named: "bad", call: func(c *Channel) error {
			return c.ResolveApproval(t.Context(), "4242", "bad")
		}},
		{name: "Draft", named: "abc", call: func(c *Channel) error { return c.Draft(t.Context(), "abc", 7, channel.Draft{Text: "Hi"}) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ch, r := recording(t, sentMessages())
			if err := c.call(ch); err == nil || !strings.Contains(err.Error(), `"`+c.named+`"`) {
				t.Errorf("%s returned %v; want an error that names %q", c.name, err, c.named)
			}
			if calls := r.Calls(); len(calls) != 0 {
				t.Errorf("%s made the calls %+v; want none", c.name, calls)
			}
		})
	}
}

func TestPipelineATextOfTwoMessagesIsSentOneMessageACall(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	text := strings.TrimSuffix(strings.Repeat(line+"\n", 40), "\n")
	for part, later := range []bool{true, false} {
		more, err := c.Send(t.Context(), "4242", text, part)
		if err != nil || more != later {
			t.Errorf("Send of the part %d = %v, %v; want %v, nil", part, more, err, later)
		}
		if calls := r.Calls(); len(calls) != part+1 || calls[part].method != "sendRichMessage" {
			t.Errorf("Send of the part %d made the calls %+v; want one sendRichMessage more", part, calls)
		}
	}
	if joined := strings.Join(markdownOf(t, r.Calls()), ""); strings.ReplaceAll(joined, "  \n", "\n") != text {
		t.Errorf("the Markdown of the two messages joined is %d units; want the text with its hard line breaks", len(units(joined)))
	}
}

func TestAPartOutsideTheTextIsAnErrorWithoutACall(t *testing.T) {
	t.Parallel()
	for _, part := range []int{-1, 1} {
		c, r := recording(t, sentMessages())
		if _, err := c.Send(t.Context(), "4242", "Hi", part); err == nil || err.Error() != fmt.Sprintf("part %d is not a message of a text of 1", part) {
			t.Errorf("Send of the part %d of a text of one message = %v; want the error naming the part and the count", part, err)
		}
		if calls := r.Calls(); len(calls) != 0 {
			t.Errorf("Send of the part %d made the calls %+v; want none", part, calls)
		}
	}
}

// stalled is a transport that answers no request until its context ends.
type stalled struct{}

func (stalled) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestPipelineASendThatTelegramDoesNotAnswerEndsAtTheTimeBound(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := through(t, stalled{})
		ended := make(chan error, 1)
		go func() {
			_, err := c.Send(t.Context(), "4242", "Hi", 0)
			ended <- err
		}()
		elapse(29 * time.Second)
		synctest.Wait()
		if len(ended) != 0 {
			t.Fatalf("Send returned %v after 29 seconds; want it still waiting", <-ended)
		}
		elapse(time.Second)
		synctest.Wait()
		select {
		case err := <-ended:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Send after 30 seconds = %v; want %v", err, context.DeadlineExceeded)
			}
		default:
			t.Errorf("Send had not returned after 30 seconds; want the error of the deadline")
		}
	})
}

// slowPoll is a transport that answers getUpdates with one private message of the owner after 50 seconds, unless the
// request's context ends first.
type slowPoll struct{}

func (slowPoll) RoundTrip(req *http.Request) (*http.Response, error) {
	answer, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-answer.Done():
	}
	body := `{"ok":true,"result":[{"update_id":9,"message":{"message_id":41,"date":1,"text":"hello",` +
		`"from":{"id":4242,"is_bot":false,"first_name":"Owner"},"chat":{"id":4242,"type":"private"}}}]}`
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func TestPipelineALongPollIsNotCutAtTheBoundOfACall(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		vars := validVariables()
		vars["DUQ_TELEGRAM_CALL_TIMEOUT"] = "5"
		built, err := newThrough(vars, slowPoll{})
		if err != nil {
			t.Fatalf("Adapter.New = %v; want nil", err)
		}
		c, ok := built.(*Channel)
		if !ok {
			t.Fatalf("Adapter.New built %T; want *Channel", built)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 55*time.Second)
		defer cancel()
		var texts []string
		err = c.Receive(ctx, func(_ context.Context, m channel.Inbound) error {
			texts = append(texts, m.Text)
			cancel()
			return nil
		})
		if err != nil || len(texts) != 1 || texts[0] != "hello" {
			t.Errorf("Receive = %v and handed over %q; want nil and Telegram's answer %q", err, texts, "hello")
		}
	})
}
