package main

import (
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	grpchealth "google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/engine"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestClientEngineQuotaCacheRefreshAndSources(t *testing.T) {
	t.Parallel()

	engines := enginecommand.NewEngines("antigravity", []string{"antigravity", "native"}, func(context.Context, string, string) error {
		return nil
	})
	nilReader := newClientEngineQuota(engines, nil)
	snap, err := nilReader.Quota(t.Context(), false)
	if err != nil || snap.Engine != "antigravity" || snap.Supported {
		t.Fatalf("nil fetch Quota() = (%+v, %v)", snap, err)
	}

	calls := 0
	now := time.Date(2026, 12, 30, 22, 0, 0, 0, time.UTC)
	q := newClientEngineQuota(engines, func(context.Context) ([]client.QuotaGroup, bool, error) {
		calls++
		return []client.QuotaGroup{{
			Name: "Gemini Models",
			Buckets: []client.QuotaBucket{{
				ID:                "gemini-5h",
				Name:              "Five Hour Limit Remaining",
				Window:            "5h",
				RemainingFraction: float64(calls) * 0.25,
			}},
		}}, true, nil
	})
	q.now = func() time.Time { return now }

	first, err := q.Quota(t.Context(), false)
	if err != nil || calls != 1 || first.Groups[0].Buckets[0].RemainingFraction != 0.25 {
		t.Fatalf("first Quota() = (%+v, %v), calls=%d", first, err, calls)
	}

	now = now.Add(5 * time.Second)
	cached, err := q.Quota(t.Context(), false)
	if err != nil || calls != 1 || !reflect.DeepEqual(cached, first) {
		t.Fatalf("cached Quota() = (%+v, %v), calls=%d", cached, err, calls)
	}

	refreshed, err := q.Quota(t.Context(), true)
	if err != nil || calls != 2 || refreshed.Groups[0].Buckets[0].RemainingFraction != 0.50 {
		t.Fatalf("refreshed Quota() = (%+v, %v), calls=%d", refreshed, err, calls)
	}

	now = now.Add(engineQuotaCacheTTL)
	expired, err := q.Quota(t.Context(), false)
	if err != nil || calls != 3 || expired.Groups[0].Buckets[0].RemainingFraction != 0.75 {
		t.Fatalf("expired Quota() = (%+v, %v), calls=%d", expired, err, calls)
	}
}

func TestBuildCoreQuotaFetcherAndEngineQuotaOptions(t *testing.T) {
	t.Parallel()

	unsupported := buildCoreQuotaFetcher(namedEngine{name: "native"}, engineadapter.Config{}, enginetest.New(enginetest.Answer("ok")), secretstest.New())
	groups, supported, err := unsupported(t.Context())
	if err != nil || supported || len(groups) != 0 {
		t.Fatalf("unsupported fetcher = (%+v, %v, %v)", groups, supported, err)
	}
	if opts := engineQuotaOptions(namedEngine{name: "native"}, engineadapter.Config{}); opts != nil {
		t.Fatalf("engineQuotaOptions(no Quota) = %+v, want nil", opts)
	}

	adapterGroups := []engineadapter.QuotaGroup{{
		Name:        "Gemini Models",
		Description: "All Gemini",
		Buckets: []engineadapter.QuotaBucket{{
			ID:                "gemini-weekly",
			Name:              "Weekly Limit Remaining",
			Description:       "Weekly refresh",
			Window:            "weekly",
			RemainingFraction: 0.86,
			ResetTime:         "2027-01-03T20:35:26Z",
		}},
	}}
	named := namedEngine{
		name: "antigravity",
		adapter: engineadapter.Adapter{
			Quota: func(context.Context, engineadapter.Config) ([]engineadapter.QuotaGroup, error) {
				return adapterGroups, nil
			},
		},
	}

	localFetcher := buildCoreQuotaFetcher(named, engineadapter.Config{}, enginetest.New(enginetest.Answer("ok")), secretstest.New())
	localGot, supported, err := localFetcher(t.Context())
	if err != nil || !supported || len(localGot) != 1 || localGot[0].Buckets[0].ID != "gemini-weekly" {
		t.Fatalf("localFetcher = (%+v, %v, %v)", localGot, supported, err)
	}

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	pools := map[models.Level][]engine.Engine{models.Default: {enginetest.New(enginetest.Answer("ok"))}}
	enginev2.RegisterEngineServiceServer(srv, remote.NewLevelPoolsServer(pools, engineQuotaOptions(named, engineadapter.Config{})...))
	grpc_health_v1.RegisterHealthServer(srv, grpchealth.NewServer())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		if serveErr := <-done; serveErr != nil && !errors.Is(serveErr, grpc.ErrServerStopped) {
			t.Errorf("Serve: %v", serveErr)
		}
	})

	conn, err := grpc.NewClient("passthrough:///engine",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := conn.Close(); closeErr != nil {
			t.Errorf("Close: %v", closeErr)
		}
	})

	rc := remote.NewClient(conn, 5*time.Second)
	remoteFetcher := buildCoreQuotaFetcher(named, engineadapter.Config{}, rc, secretstest.New())
	remoteGot, supported, err := remoteFetcher(t.Context())
	if err != nil || !supported || !reflect.DeepEqual(remoteGot, localGot) {
		t.Fatalf("remoteFetcher = (%+v, %v, %v), want %+v", remoteGot, supported, err, localGot)
	}

	errNamed := namedEngine{
		name: "antigravity",
		adapter: engineadapter.Adapter{
			Quota: func(context.Context, engineadapter.Config) ([]engineadapter.QuotaGroup, error) {
				return nil, errors.New("boom")
			},
		},
	}
	errFetcher := buildCoreQuotaFetcher(errNamed, engineadapter.Config{}, enginetest.New(enginetest.Answer("ok")), secretstest.New())
	if _, _, err := errFetcher(t.Context()); err == nil {
		t.Fatal("expected error from failing local quota adapter")
	}
}
