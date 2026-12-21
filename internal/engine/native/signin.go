package native

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/process"
)

// checkKey asks the provider for its models with the key, within the time limit; it is how a key is checked.
func checkKey(ctx context.Context, cfg adapter.Config, key string) error {
	_, err := process.Timed(ctx, cfg.Timeout, func(ctx context.Context) (struct{}, error) {
		var list struct{}
		return list, do(ctx, &http.Client{Transport: cfg.Provider.Transport}, request{method: http.MethodGet, url: cfg.Provider.URL + "/models", key: key, body: http.NoBody}, func(body io.Reader) error {
			return json.NewDecoder(body).Decode(&list)
		})
	}, nil)
	return err
}

// SignedIn reports whether the provider accepts the kept key.
func SignedIn(ctx context.Context, cfg adapter.Config) (bool, error) {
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
// accepts, within the dialogue's check. A refused key ends the attempt with errKeyRefused as an adapter.RefusalError. The
// provider has no sign-in of its own, so the owner's terminal is not used.
func Login(ctx context.Context, cfg adapter.Config, d adapter.Dialogue, _ adapter.Terminal) error {
	key, err := d.Ask(ctx, keyQuestion)
	if err != nil {
		return err
	}
	return d.Check(ctx, func(ctx context.Context) error {
		err := checkKey(ctx, cfg, key)
		switch {
		case errors.Is(err, engine.ErrSignedOut):
			return adapter.RefusalError{Err: errKeyRefused}
		case err != nil:
			return err
		}
		return cfg.Credentials.Save(ctx, key)
	})
}
