package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os/exec"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// signedInByGateway is the error of a sign-in of an engine without a runtime: the gateway signs it in.
func signedInByGateway(name string) error {
	return fmt.Errorf("DUQ_ENGINE: the engine %s is signed in by duq-gateway login", name)
}

// login runs attempts of the sign-in of the configured engine's runtime, with what the engine later runs with, on the
// program's terminal, until one is not refused: a runtime's own sign-in on its own screen there, and Duq's questions
// and checks on Duq's screen of a sign-in. A sign-in that fails once SIGINT or SIGTERM has arrived, or whose question
// was interrupted, ends with errInterrupted.
func login(lookup lookup, s streams) error {
	err := untilSignalled(func(ctx context.Context) error {
		err := withRuntime(lookup, s, func(adapter engine.Adapter, cfg engine.Config) error {
			owner := engine.Terminal{In: s.in, Out: s.out, Err: s.err}
			return signInUntilAccepted(ctx, screen.ForSignIn(s.in, s.out), func(ctx context.Context, d engine.Dialogue) error {
				return adapter.Login(ctx, cfg, d, owner)
			})
		})
		if err != nil && ctx.Err() != nil {
			return errInterrupted
		}
		return err
	})
	if errors.Is(err, screen.ErrInterrupted) {
		return errInterrupted
	}
	return err
}

// loginStatus asks the configured engine whether its runtime is signed in. It returns errStatus when it is not, and
// an error that ends the program with the exit status 2 when it cannot tell, so that the two are told apart.
func loginStatus(lookup lookup, s streams) error {
	var signedIn bool
	err := untilSignalled(func(ctx context.Context) error {
		return withRuntime(lookup, s, func(adapter engine.Adapter, cfg engine.Config) error {
			var err error
			signedIn, err = adapter.SignedIn(ctx, cfg)
			return err
		})
	})
	switch {
	case err != nil:
		return &codedError{code: 2, err: err}
	case !signedIn:
		return errStatus
	default:
		return nil
	}
}

// withRuntime runs use with the adapter of the configured engine and its configuration, its credentials kept by the
// gateway, and names the variable of the runtime's executable in the error of a runtime that could not be started.
func withRuntime(lookup lookup, s streams, use func(engine.Adapter, engine.Config) error) error {
	adapter, cfg, gatewayAddr, err := runtimeAdapter(lookup, slog.New(slog.NewJSONHandler(s.err, nil)), signedInByGateway)
	if err != nil {
		return err
	}
	gateway, err := grpc.NewClient(gatewayAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("DUQ_GATEWAY_ADDR: %w", err)
	}
	cfg.Credentials = remote.NewCredentials(gateway)
	return errors.Join(runtimeError(use(adapter, cfg)), gateway.Close())
}

// runtimeError names the variable of the runtime's executable in the error of a runtime that could not be started.
func runtimeError(err error) error {
	var startErr *exec.Error
	var pathErr *fs.PathError
	if errors.As(err, &startErr) || errors.As(err, &pathErr) {
		return fmt.Errorf("DUQ_ENGINE_COMMAND: %w", err)
	}
	return err
}

// signInUntilAccepted runs attempts of login through s until one ends otherwise than refused. The text of a refused
// attempt is shown on s, and the next attempt starts.
func signInUntilAccepted(ctx context.Context, s screen.SignIn, login func(context.Context, engine.Dialogue) error) error {
	for {
		err := login(ctx, s)
		var refusal engine.Refusal
		if !errors.As(err, &refusal) {
			return err
		}
		if err := s.Refused(ctx, refusal.Error()); err != nil {
			return err
		}
	}
}
