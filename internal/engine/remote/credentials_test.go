package remote_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/engine/remote"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
)

// kept is an engine.Credentials of the test that keeps its secret in memory.
type kept struct {
	secret string
	found  bool
}

func (k *kept) Load(context.Context) (string, bool, error) { return k.secret, k.found, nil }

func (k *kept) Save(_ context.Context, secret string) error {
	k.secret, k.found = secret, true
	return nil
}

func (k *kept) Remove(context.Context) error {
	k.secret, k.found = "", false
	return nil
}

func TestTheCredentialsServiceKeepsTheEnginesSecret(t *testing.T) {
	t.Parallel()
	store := &kept{}
	c := remote.NewCredentials(connect(t, func(s *grpc.Server) {
		enginev1.RegisterCredentialsServiceServer(s, remote.NewCredentialsServer(store))
	}))
	if err := c.Save(t.Context(), "T"); err != nil {
		t.Fatal(err)
	}
	if store.secret != "T" || !store.found {
		t.Errorf("the served store keeps %+v, want T", store)
	}
	secret, found, err := c.Load(t.Context())
	if err != nil || !found || secret != "T" {
		t.Errorf("the first load returned %q, %v, %v, want T", secret, found, err)
	}
	if err := c.Remove(t.Context()); err != nil {
		t.Fatal(err)
	}
	secret, found, err = c.Load(t.Context())
	if err != nil || found || secret != "" {
		t.Errorf("the load after the removal returned %q, %v, %v, want nothing kept", secret, found, err)
	}
}
