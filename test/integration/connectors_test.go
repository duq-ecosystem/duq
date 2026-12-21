package integration

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestTheConnectorsInPostgresKeepTheContract(t *testing.T) {
	t.Parallel()
	connectorstest.Contract(t, func(t *testing.T) connectorstest.Stores {
		t.Helper()
		return connectorspg.New(migratedPool(t))
	})
}

// handled is an http.RoundTripper that serves every request in the test's process with its handler.
type handled struct{ http.Handler }

func (h handled) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func TestAToolPostgresCannotKeepIsLeftOutOfAConnection(t *testing.T) {
	t.Parallel()
	store := connectorspg.New(migratedPool(t))
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	for _, name := range []string{"good", "b\x00d"} {
		server.AddTool(&sdk.Tool{Name: name, InputSchema: json.RawMessage(`{"type":"object"}`)},
			func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
				return &sdk.CallToolResult{}, nil
			})
	}
	transport := handled{sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server },
		&sdk.StreamableHTTPOptions{JSONResponse: true})}
	manager, err := manager.New(store, store, mcp.New(transport, time.Minute, 100000, 10485760, slog.New(slog.DiscardHandler)),
		registry.New(transport, "https://registry.test", 1, time.Minute), secretstest.New(), manager.NewSignIns("", time.Minute, time.Minute, nil), 200, 16384)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := manager.Connect(t.Context(), "https://srv.test/mcp"); err != nil {
		t.Fatalf("Connect returned %v", err)
	}

	tools, err := store.Tools(t.Context(), "srv-test")
	if err != nil || len(tools) != 1 || tools[0].Name != "good" {
		t.Fatalf("the store holds the tools %+v, %v; want good only", tools, err)
	}
}
