package native

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/step"
)

// checkKey asks the provider for its models with the key, within the time limit; it is how a key is checked.
func checkKey(ctx context.Context, cfg adapter.Config, key string) error {
	_, err := step.Timed(ctx, cfg.Timeout, func(ctx context.Context) (struct{}, error) {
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
	if errors.Is(err, engine.ErrSignedOut) {
		return false, nil
	}
	return err == nil, err
}

// keyQuestion is what the sign-in asks the owner.
const keyQuestion = "API key of the model provider"

// errKeyRefused ends an attempt whose key the provider refused.
var errKeyRefused = errors.New("the provider refused this key")

// Login runs one attempt of the sign-in by the API key, checked with GET <URL>/models. A key the provider refuses
// ends the attempt with errKeyRefused as an adapter.RefusalError.
func Login(ctx context.Context, cfg adapter.Config, d adapter.Dialogue) error {
	return adapter.Secret{Question: keyQuestion, Check: func(ctx context.Context, key string) error {
		err := checkKey(ctx, cfg, key)
		if errors.Is(err, engine.ErrSignedOut) {
			return adapter.RefusalError{Err: errKeyRefused}
		}
		return err
	}}.Login(ctx, cfg, d)
}
