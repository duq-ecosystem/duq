package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
)

// Setup is what the agent signs its engine in with, through a dialogue with the owner in the default channel.
type Setup struct {
	// Channel is the default channel; it is also one of the agent's channels.
	Channel channel.Setup
	// SignedIn reports whether the engine is signed in.
	SignedIn func(context.Context) (bool, error)
	// Login runs one attempt of the engine's sign-in through the dialogue.
	Login     func(context.Context, engine.Dialogue) error
	Questions engine.Questions
	Progress  engine.Progress
}

// The texts of the sign-in dialogue. A channel's name is inserted where a text has %s.
const (
	signedInText  = "Signed in."
	failedText    = "The sign-in failed: %s"
	tryAgainText  = "The sign-in failed: %s. Send me any message to try again."
	linkSentText  = "Sent you the sign-in link in %s."
	waitingText   = "Waiting for your answer in %s."
	receivedText  = "Answer received."
	staleAnswer   = "That answer came to a sign-in that is no longer running; it was not used."
	linkMessage   = "%s:\n%s"
	noAccountText = "the owner has no account in the default channel %s"
)

// errDialogue marks an error of the dialogue itself: a send, a deletion, a record or a report that failed. It stops
// the core; any other error of an attempt is the runtime's or the provider's refusal and is reported to the owner.
var errDialogue = errors.New("the sign-in dialogue failed")

// waiting is the question of a sign-in that waits for the owner's answer.
type waiting struct {
	id     int64
	answer chan string
}

// begin keeps the address of the owner's account in the default channel and, when the engine is signed in, tells the
// runner so, which greets the owner once Run has opened the inbox; otherwise it asks the sign-in loop to sign the
// engine in, and the greeting follows the sign-in.
func (a *Agent) begin(ctx context.Context, accounts []identity.Account) error {
	i := slices.IndexFunc(accounts, func(account identity.Account) bool { return account.Channel == a.setup.Channel.Name() })
	if i < 0 {
		return fmt.Errorf(noAccountText, a.setup.Channel.Name())
	}
	a.address = accounts[i].Address
	signedIn, err := a.setup.SignedIn(ctx)
	if err != nil {
		return err
	}
	if !signedIn {
		a.signIn <- struct{}{}
		return nil
	}
	a.greetOnceSignedIn()
	return nil
}

// greetOnceSignedIn is the one place that has the owner greeted on the version: it tells the runner that the engine
// is signed in, and the runner greets the owner. It is called when the start finds the engine signed in and when the
// sign-in loop has signed it in; a signal already waiting stands for this one.
func (a *Agent) greetOnceSignedIn() {
	select {
	case a.signedIn <- struct{}{}:
	default:
	}
}

// signInWhenSignedOut asks the sign-in loop to sign the engine in when err of a model call says it is signed out,
// unless it is asked already.
func (a *Agent) signInWhenSignedOut(err error) {
	if !errors.Is(err, engine.ErrSignedOut) {
		return
	}
	select {
	case a.signIn <- struct{}{}:
	default:
	}
}

// signIns signs the engine in each time it is asked to and finds the engine signed out, until ctx ends. An error of
// the dialogue, or of asking whether the engine is signed in, is reported as the failed step and ends it.
func (a *Agent) signIns(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-a.signIn:
		}
		err := a.signInOnce(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			report := a.setup.Progress.Report(ctx, engine.Step{Text: err.Error(), Outcome: engine.OutcomeFailed})
			return errors.Join(err, report)
		}
	}
}

// signInOnce runs attempts of the sign-in until one succeeds, when the engine is signed out. After a refused attempt
// the owner starts the next one by sending any message. Success is told to the owner and to the runner, which greets.
func (a *Agent) signInOnce(ctx context.Context) error {
	signedIn, err := a.setup.SignedIn(ctx)
	if err != nil || signedIn {
		return err
	}
	if err := a.attempts(ctx); err != nil {
		return err
	}
	if err := a.tell(ctx, signedInText); err != nil {
		return err
	}
	if err := a.report(ctx, engine.Step{Text: signedInText, Outcome: engine.OutcomeSignedIn}); err != nil {
		return err
	}
	a.greetOnceSignedIn()
	return nil
}

// attempts runs attempts of the sign-in until one succeeds; after a refused one the owner starts the next by sending
// any message.
func (a *Agent) attempts(ctx context.Context) error {
	d := &dialogue{a: a}
	for {
		err := a.setup.Login(ctx, d)
		if err == nil || errors.Is(err, errDialogue) || ctx.Err() != nil {
			return err
		}
		cause := strings.TrimSuffix(err.Error(), ".")
		if err := a.report(ctx, engine.Step{Text: fmt.Sprintf(failedText, cause)}); err != nil {
			return err
		}
		if _, err := d.Ask(ctx, fmt.Sprintf(tryAgainText, cause)); err != nil {
			return err
		}
	}
}

// tell sends text to the owner in the default channel.
func (a *Agent) tell(ctx context.Context, text string) error {
	if err := a.setup.Channel.Send(ctx, a.address, text); err != nil {
		return fmt.Errorf("%w: send to the owner through %s: %w", errDialogue, a.setup.Channel.Name(), err)
	}
	return nil
}

// report tells whoever follows the sign-in about its step.
func (a *Agent) report(ctx context.Context, step engine.Step) error {
	if err := a.setup.Progress.Report(ctx, step); err != nil {
		return fmt.Errorf("%w: report the step %q: %w", errDialogue, step.Text, err)
	}
	return nil
}

// answer takes the message of the owner in the default channel when it answers a question of a sign-in, and reports
// whether it did. The answer of the waiting question is deleted and handed to it; a message sent while a question of
// a sign-in that is gone waited is deleted and not used, and the owner is told so.
func (a *Agent) answer(ctx context.Context, m channel.Inbound) (bool, error) {
	a.mu.Lock()
	w := a.waiting
	a.waiting = nil
	a.mu.Unlock()
	if w != nil {
		if err := a.delete(ctx, m); err != nil {
			return false, err
		}
		if err := a.setup.Questions.Answer(ctx, w.id); err != nil {
			return false, err
		}
		w.answer <- m.Text
		return true, nil
	}
	covered, err := a.setup.Questions.Covers(ctx, m.Sent)
	if err != nil || !covered {
		return false, err
	}
	if err := a.delete(ctx, m); err != nil {
		return false, err
	}
	return true, a.setup.Channel.Send(ctx, m.Address, staleAnswer)
}

// delete deletes the owner's message from the default channel.
func (a *Agent) delete(ctx context.Context, m channel.Inbound) error {
	if err := a.setup.Channel.Delete(ctx, m); err != nil {
		return fmt.Errorf("delete the owner's answer %s:%s: %w", a.setup.Channel.Name(), m.ID, err)
	}
	return nil
}

// dialogue is the engine's sign-in dialogue with the owner in the default channel.
type dialogue struct {
	a *Agent
}

// Link sends the owner the prompt and the link under it.
func (d *dialogue) Link(ctx context.Context, prompt, link string) error {
	if err := d.a.tell(ctx, fmt.Sprintf(linkMessage, prompt, link)); err != nil {
		return err
	}
	return d.a.report(ctx, engine.Step{Text: fmt.Sprintf(linkSentText, d.a.setup.Channel.Name())})
}

// Ask records the question, sends it, and waits for the owner's answer, which the agent takes from the channel; an
// answer of spaces only is asked again.
func (d *dialogue) Ask(ctx context.Context, question string) (string, error) {
	for {
		answer, err := d.ask(ctx, question)
		if err != nil {
			return "", err
		}
		if answer = strings.TrimSpace(answer); answer != "" {
			return answer, d.a.report(ctx, engine.Step{Text: receivedText})
		}
	}
}

// ask asks the question once and returns the answer as sent.
func (d *dialogue) ask(ctx context.Context, question string) (string, error) {
	q, err := d.a.setup.Questions.Open(ctx)
	if err != nil {
		return "", fmt.Errorf("%w: record the question: %w", errDialogue, err)
	}
	w := &waiting{id: q.ID, answer: make(chan string, 1)}
	d.a.mu.Lock()
	d.a.waiting = w
	d.a.mu.Unlock()
	defer func() {
		d.a.mu.Lock()
		if d.a.waiting == w {
			d.a.waiting = nil
		}
		d.a.mu.Unlock()
	}()
	if err := d.a.tell(ctx, question); err != nil {
		return "", err
	}
	if err := d.a.report(ctx, engine.Step{Text: fmt.Sprintf(waitingText, d.a.setup.Channel.Name())}); err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case answer := <-w.answer:
		return answer, nil
	}
}
