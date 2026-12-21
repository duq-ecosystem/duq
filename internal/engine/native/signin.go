package native

import (
	"context"
	"errors"
	"net/http"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/process"
)

// checkKey asks the provider for its models with the key, within the time limit; it is how a key is checked.
func checkKey(ctx context.Context, cfg engine.Config, key string) error {
	models := openai.NewModelService(options(cfg, &http.Client{Transport: cfg.Transport})...)
	_, err := process.Timed(ctx, cfg.Timeout, func(ctx context.Context) (struct{}, error) {
		_, err := models.List(ctx, option.WithAPIKey(key))
		return struct{}{}, named(err)
	}, nil)
	return err
}

// SignedIn reports whether the provider accepts the kept key.
func SignedIn(ctx context.Context, cfg engine.Config) (bool, error) {
	key, ok, err := cfg.Credentials.Load(ctx)
	if err != nil || !ok {
		return false, err
	}
	err = checkKey(ctx, cfg, key)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, engine.ErrSignedOut):
		return false, nil
	default:
		return false, err
	}
}

// keyQuestion is what the sign-in asks the owner.
const keyQuestion = "API key of the model provider"

// errKeyRefused ends an attempt whose key the provider refused.
var errKeyRefused = errors.New("the provider refused this key")

// Login asks the owner for the API key in the dialogue, checks it with GET <URL>/models, and keeps a key the provider
// accepts, within the dialogue's check. A refused key ends the attempt with errKeyRefused as an engine.RefusalError. The
// provider has no sign-in of its own, so the owner's terminal is not used.
func Login(ctx context.Context, cfg engine.Config, d engine.Dialogue, _ engine.Terminal) error {
	key, err := d.Ask(ctx, keyQuestion)
	if err != nil {
		return err
	}
	return d.Check(ctx, func(ctx context.Context) error {
		err := checkKey(ctx, cfg, key)
		switch {
		case errors.Is(err, engine.ErrSignedOut):
			return engine.RefusalError{Err: errKeyRefused}
		case err != nil:
			return err
		}
		return cfg.Credentials.Save(ctx, key)
	})
}
