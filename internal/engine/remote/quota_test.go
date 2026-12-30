package remote

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/models"
)

// Pipeline: Antigravity adapter parses subscription quota and forwards it over EngineService
func TestPipelineRemoteEngineQuotaRoundTripsAndHandlesUnsupported(t *testing.T) {
	t.Parallel()
	pools := map[models.Level][]engine.Engine{
		models.Default: {enginetest.New(enginetest.Answer("ok"))},
	}

	unsupportedClient := NewClient(connect(t, serve(t, NewLevelPoolsServer(pools))), 5*time.Second)
	groups, supported, err := unsupportedClient.Quota(t.Context())
	if err != nil || supported || len(groups) != 0 {
		t.Fatalf("unsupported Quota() = (%+v, %v, %v), want empty, false, nil", groups, supported, err)
	}

	want := []QuotaGroup{{
		Name:        "Gemini Models",
		Description: "Models within this group",
		Buckets: []QuotaBucket{{
			ID:                "gemini-5h",
			Name:              "Five Hour Limit Remaining",
			Description:       "Refreshes in 2 hours",
			Window:            "5h",
			RemainingFraction: 0.8,
			ResetTime:         "2026-12-31T01:12:05Z",
		}},
	}}
	supportedServer := NewLevelPoolsServer(pools, WithQuota(func(context.Context) ([]QuotaGroup, error) {
		return want, nil
	}))
	supportedClient := NewClient(connect(t, serve(t, supportedServer)), 5*time.Second)
	got, supported, err := supportedClient.Quota(t.Context())
	if err != nil || !supported || !reflect.DeepEqual(got, want) {
		t.Fatalf("supported Quota() = (%+v, %v, %v), want (%+v, true, nil)", got, supported, err, want)
	}

	failingServer := NewLevelPoolsServer(pools, WithQuota(func(context.Context) ([]QuotaGroup, error) {
		return nil, errors.New("quota backend down")
	}))
	failingClient := NewClient(connect(t, serve(t, failingServer)), 5*time.Second)
	if _, _, err := failingClient.Quota(t.Context()); err == nil || !strings.Contains(err.Error(), "quota backend down") {
		t.Fatalf("failing Quota() err = %v, want quota backend down", err)
	}
}
