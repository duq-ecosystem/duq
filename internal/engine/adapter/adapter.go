// Package adapter is what an engine adapter declares to the composition root and the installer: how it is built,
// configured, set up and signed in. The application does not import it.
package adapter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// Credentials keeps what the sign-in of one engine handed to Duq.
type Credentials interface {
	// Load returns the kept secret and whether there is one.
	Load(ctx context.Context) (string, bool, error)
	// Save keeps secret in place of the kept one.
	Save(ctx context.Context, secret string) error
	// Remove removes the kept secret, so that the engine is signed out.
	Remove(ctx context.Context) error
}

// Config is what every adapter gets.
type Config struct {
	// Model is the runtime's identifier of the model.
	Model string
	// Timeout is the longest a call may take.
	Timeout time.Duration
	// Log receives what the runtime reports outside its protocol.
	Log *slog.Logger
	// Credentials keeps what the sign-in handed to Duq, for an adapter that uses it.
	Credentials Credentials
	// Place is where the runtime is, for an adapter that starts one.
	Place Place
	// Listen listens on TCP at an address, for an adapter that serves Duq's tools to its runtime.
	Listen func(ctx context.Context, addr string) (net.Listener, error)
	// Provider is the model provider, for an adapter that calls one.
	Provider Provider
}

// KeptSecret returns the secret the sign-in handed to Duq; without a kept one the engine is signed out.
func (c Config) KeptSecret(ctx context.Context) (string, error) {
	secret, ok, err := c.Credentials.Load(ctx)
	if err == nil && !ok {
		err = engine.ErrSignedOut
	}
	return secret, err
}

// Place is where a vendor's runtime is.
type Place struct {
	// Command is the absolute path of the runtime's executable.
	Command string
	// Dir is the absolute path of the directory that holds everything the runtime stores.
	Dir string
	// Path is the value of PATH the runtime is started with, for an adapter that passes it.
	Path string
}

// Provider is the model provider an adapter calls.
type Provider struct {
	// URL is the address of the model provider.
	URL string
	// Transport carries the calls to the model provider.
	Transport http.RoundTripper
}

// Dialogue is where a sign-in talks to the owner on Duq's own screen of the installation's terminal.
type Dialogue interface {
	// Ask asks the owner for a value and returns it without the spaces around it, never empty.
	Ask(ctx context.Context, question string) (string, error)
	// Check runs run, which works on the owner's last answer, while the owner is shown that it is being checked, then
	// shows the outcome; it returns run's error.
	Check(ctx context.Context, run func(ctx context.Context) error) error
}

// Terminal is the owner's terminal. A runtime whose sign-in is a dialogue of its own runs it there, on its own screen:
// Duq neither redraws it nor types into it.
type Terminal struct {
	// In is the terminal's input, which the runtime reads the owner's keys from.
	In *os.File
	// Out and Err are the terminal's output and error output.
	Out, Err io.Writer
}

// RefusalError is the error of a sign-in attempt whose key or token was refused. The owner is shown its text and a new
// attempt starts.
type RefusalError struct {
	Err error
}

func (r RefusalError) Error() string { return r.Err.Error() }

func (r RefusalError) Unwrap() error { return r.Err }

// Secret is the sign-in by a secret the owner gives Duq's question: a key or a token.
type Secret struct {
	// Question is what the owner is asked.
	Question string
	// Form returns the secret of the owner's answer, or the error of an answer that has not the form of one; nil for a
	// secret that is the answer as it is.
	Form func(answer string) (string, error)
	// Check asks the runtime or the provider whether it accepts the secret; a secret it refuses is a RefusalError.
	Check func(ctx context.Context, secret string) error
}

// Login runs one attempt in the dialogue d: it asks the owner the question and, within the dialogue's check, checks
// the secret of the answer and keeps one that is accepted in cfg.Credentials. An answer without the form of a secret
// ends the attempt with a RefusalError before anything is checked.
func (s Secret) Login(ctx context.Context, cfg Config, d Dialogue) error {
	secret, err := d.Ask(ctx, s.Question)
	if err != nil {
		return err
	}
	if s.Form != nil {
		if secret, err = s.Form(secret); err != nil {
			return RefusalError{Err: err}
		}
	}
	return d.Check(ctx, func(ctx context.Context) error {
		if err := s.Check(ctx, secret); err != nil {
			return err
		}
		return cfg.Credentials.Save(ctx, secret)
	})
}

// Setup is what the installer needs to set the adapter's runtime up.
type Setup struct {
	// Description is one line that names the runtime and what the owner signs in with.
	Description string
	// URL is the address of the model provider the installer writes, or empty.
	URL string
	// Install is the shell command of the vendor's installer of the runtime; empty for an adapter without a runtime.
	Install string
	// Executable is the path of the installed executable, relative to the home directory; empty for an adapter
	// without a runtime.
	Executable string
}

// Adapter is one engine adapter.
type Adapter struct {
	// New returns the engine; the runtime starts with the first call.
	New func(Config) engine.Engine
	// Text returns the bytes of the text the adapter sends for the context of the request, a request that builds a new
	// session included.
	Text func(engine.Request) int
	// RequestBytes returns the most bytes of that text one request carries on the model of the window: the bound of the
	// adapter's runtime, or, for an adapter whose runtime has none, what the window carries, Window.RequestBytes.
	RequestBytes func(Window) (int, error)
	// RuntimeSignIn runs the runtime's own sign-in once on the owner's terminal t, before the attempts of Login; nil
	// for an adapter whose runtime has none.
	RuntimeSignIn func(ctx context.Context, cfg Config, t Terminal) error
	// RuntimeSignInSteps tells the owner, in order, what the screen of RuntimeSignIn asks of them and what follows it.
	// Duq's screen of a sign-in shows the steps before RuntimeSignIn runs, and nothing when there are none.
	RuntimeSignInSteps []string
	// Login runs one attempt of what Duq itself asks and checks in the dialogue d. An attempt whose key or token was
	// refused ends with a RefusalError.
	Login func(ctx context.Context, cfg Config, d Dialogue) error
	// SignedIn is the adapter's own question of whether it is signed in, which may ask its runtime or its provider. It
	// is asked on the installer's terminal alone; a run without a terminal reads what Config.Credentials keeps.
	SignedIn func(ctx context.Context, cfg Config) (bool, error)
	// Credentials says whether the adapter keeps what its sign-in obtains in Config.Credentials. Only such an adapter
	// has a kept sign-in, the fact a run without a terminal reads; the sign-in of any other is not asked there.
	Credentials bool
	// Runtime says whether the adapter starts a vendor's program, the runtime, which runs in a container of its own.
	Runtime bool
	// Setup is what the installer needs.
	Setup Setup
}

// Window is what the table of models states of a model, in tokens; the zero Window is of a model the table states
// nothing of.
type Window struct {
	// Context is the context window: the most tokens of a request and its answer together.
	Context int
	// Output is the most tokens of an answer.
	Output int
}

// RequestBytes returns the most bytes of text of a request that leave the window its longest answer. A token is at
// least one byte of text, so a text of that many bytes is at most that many tokens. A window that leaves no request is
// an error.
func (w Window) RequestBytes() (int, error) {
	if w.Context <= w.Output {
		return 0, errors.New("no context window above the longest answer")
	}
	return w.Context - w.Output, nil
}

// Fits returns the adapter's measure on the model of the window w: whether the context of a request is within what
// one request of the adapter carries. The context is compacted by it and by nothing else.
func (a Adapter) Fits(w Window) (func(engine.Request) bool, error) {
	most, err := a.RequestBytes(w)
	if err != nil {
		return nil, err
	}
	return func(req engine.Request) bool { return a.Text(req) <= most }, nil
}

// Named returns the adapter of adapters named name; an unknown name is an error that names the engines there are.
func Named(adapters map[string]Adapter, name string) (Adapter, error) {
	adapter, ok := adapters[name]
	if !ok {
		return Adapter{}, fmt.Errorf("unknown engine %q: one of %s", name, strings.Join(slices.Sorted(maps.Keys(adapters)), ", "))
	}
	return adapter, nil
}
