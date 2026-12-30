package client_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"connectrpc.com/connect"

	"github.com/duq-ecosystem/duq/internal/client"
	clientv1 "github.com/duq-ecosystem/duq/internal/gen/duq/client/v1"
	"github.com/duq-ecosystem/duq/internal/gen/duq/client/v1/clientv1connect"
)

type stubQuotaReader struct {
	refreshes []bool
	snap      client.EngineQuota
	err       error
}

func (r *stubQuotaReader) Quota(_ context.Context, refresh bool) (client.EngineQuota, error) {
	r.refreshes = append(r.refreshes, refresh)
	return r.snap, r.err
}

// Pipeline: ClientService GetEngineQuota delegates to EngineQuotaReader
func TestPipelineClientServiceGetEngineQuota(t *testing.T) {
	t.Parallel()

	unconfigured := newFixture(t, nil)
	_, err := unconfigured.client.GetEngineQuota(t.Context(), connect.NewRequest(&clientv1.GetEngineQuotaRequest{}))
	if connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("unconfigured GetEngineQuota code = %v, want unimplemented", connect.CodeOf(err))
	}

	reader := &stubQuotaReader{
		snap: client.EngineQuota{
			Engine:    "antigravity",
			Supported: true,
			Groups: []client.QuotaGroup{{
				Name:        "Gemini Models",
				Description: "Gemini group",
				Buckets: []client.QuotaBucket{{
					ID:                "gemini-5h",
					Name:              "Five Hour Limit Remaining",
					Description:       "Refreshes in 2 hours",
					Window:            "5h",
					RemainingFraction: 0.81,
					ResetTime:         "2026-12-31T01:12:05Z",
				}},
			}},
		},
	}
	path, handler := client.Handler(
		stubQueries{}, failingCommands{}, failingEngines{}, stubStatus{}, stubNodeActions{},
		func(context.Context, string) error { return nil },
		client.WithEngineQuota(reader),
	)
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	cli := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")

	res, err := cli.GetEngineQuota(t.Context(), connect.NewRequest(&clientv1.GetEngineQuotaRequest{Refresh: false}))
	if err != nil {
		t.Fatalf("GetEngineQuota(false) error = %v", err)
	}
	if res.Msg.GetEngine() != "antigravity" || !res.Msg.GetSupported() || len(res.Msg.GetGroups()) != 1 {
		t.Fatalf("GetEngineQuota(false) = %+v", res.Msg)
	}
	b := res.Msg.GetGroups()[0].GetBuckets()[0]
	if b.GetId() != "gemini-5h" || b.GetWindow() != "5h" || b.GetRemainingFraction() != 0.81 || b.GetResetTime() != "2026-12-31T01:12:05Z" {
		t.Fatalf("bucket = %+v", b)
	}

	if _, err := cli.GetEngineQuota(t.Context(), connect.NewRequest(&clientv1.GetEngineQuotaRequest{Refresh: true})); err != nil {
		t.Fatalf("GetEngineQuota(true) error = %v", err)
	}
	if len(reader.refreshes) != 2 || reader.refreshes[0] || !reader.refreshes[1] {
		t.Fatalf("refreshes = %v, want [false true]", reader.refreshes)
	}

	reader.err = errors.New("quota failure")
	if _, err := cli.GetEngineQuota(t.Context(), connect.NewRequest(&clientv1.GetEngineQuotaRequest{})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("failing GetEngineQuota code = %v, want internal", connect.CodeOf(err))
	}
}
