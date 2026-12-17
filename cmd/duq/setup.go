package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/nats-io/nats.go"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/bus"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/telegram"
	"github.com/duq-ecosystem/duq/internal/engine"
	signinv1 "github.com/duq-ecosystem/duq/internal/gen/duq/signin/v1"
)

// checked returns the limits of the agent, and refuses a time limit of a sign-in that is not above zero.
func (c config) checked() (agent.Limits, error) {
	limits, err := c.limits()
	if err != nil {
		return agent.Limits{}, err
	}
	return limits, c.check()
}

// channels returns the channels of the core and the default channel among them.
func (c config) channels(log *slog.Logger) (*telegram.Channel, channel.Setup, error) {
	tg, err := telegram.New(telegram.Config{
		Token:       c.TelegramToken,
		APIURL:      c.TelegramAPIURL.String(),
		PollTimeout: c.TelegramPollTimeout,
	}, log)
	if err != nil {
		return nil, nil, err
	}
	setup, err := setupChannel([]channel.Channel{tg}, c.DefaultChannel)
	return tg, setup, err
}

// setupChannel returns the channel named name among channels, which must be able to lead the setup dialogue: the
// default channel of DUQ_DEFAULT_CHANNEL.
func setupChannel(channels []channel.Channel, name string) (channel.Setup, error) {
	for _, ch := range channels {
		if ch.Name() != name {
			continue
		}
		setup, ok := ch.(channel.Setup)
		if !ok {
			return nil, fmt.Errorf("DUQ_DEFAULT_CHANNEL: the channel %s cannot lead the setup dialogue", name)
		}
		return setup, nil
	}
	return nil, fmt.Errorf("DUQ_DEFAULT_CHANNEL: no channel named %q is run by the core", name)
}

// SignInConfig holds the time limits of a sign-in that reads its runtime's screen, in seconds.
type SignInConfig struct {
	LinkTimeout    int `env:"DUQ_ENGINE_SIGNIN_LINK_TIMEOUT,required,notEmpty"`
	OutcomeTimeout int `env:"DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT,required,notEmpty"`
}

// check refuses a limit that is not above zero.
func (c SignInConfig) check() error {
	if c.LinkTimeout <= 0 {
		return fmt.Errorf("DUQ_ENGINE_SIGNIN_LINK_TIMEOUT: not above zero: %d", c.LinkTimeout)
	}
	if c.OutcomeTimeout <= 0 {
		return fmt.Errorf("DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT: not above zero: %d", c.OutcomeTimeout)
	}
	return nil
}

// signInRequestID is the request identifier of every step of a sign-in on the bus.
const signInRequestID = "signin"

// progress publishes the steps of the engine's sign-in on the bus, for the installer that follows it.
type progress struct {
	nc *nats.Conn
}

// outcome returns the bus's outcome of a step of the engine port's outcome.
func outcome(o engine.Outcome) signinv1.Outcome {
	switch o {
	case engine.OutcomeSignedIn:
		return signinv1.Outcome_OUTCOME_SIGNED_IN
	case engine.OutcomeFailed:
		return signinv1.Outcome_OUTCOME_FAILED
	default:
		return signinv1.Outcome_OUTCOME_UNSPECIFIED
	}
}

// Report publishes the step.
func (p progress) Report(_ context.Context, step engine.Step) error {
	msg := &signinv1.Progress{Text: step.Text, Outcome: outcome(step.Outcome)}
	return bus.Publish(p.nc, bus.SignInProgressSubject, signInRequestID, msg)
}
