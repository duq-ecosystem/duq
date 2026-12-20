package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestTheConnectorsInPostgresKeepTheContract(t *testing.T) {
	t.Parallel()
	connectorstest.Contract(t, func(t *testing.T) connectors.Store { return connectorspg.New(migratedPool(t)) })
}

// handlerTransport is an http.RoundTripper that serves every request in the test's process with its handler.
type handlerTransport struct {
	handler http.Handler
}

func (h handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func TestTheStoreKeepsWhatTheManagerGivesIt(t *testing.T) {
	t.Parallel()
	store := connectorspg.New(migratedPool(t))
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	for _, name := range []string{"good", "bad\x00"} {
		server.AddTool(&sdk.Tool{Name: name, Description: "Does " + name, InputSchema: json.RawMessage(`{"type":"object"}`)},
			func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
				return &sdk.CallToolResult{}, nil
			})
	}
	transport := handlerTransport{handler: sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server },
		&sdk.StreamableHTTPOptions{JSONResponse: true})}
	manager, err := connectors.NewManager(connectors.Outside{
		Store: store, Client: mcp.New(transport, time.Minute, mcp.Limits{Result: 100000, Body: 10485760}),
		Registry: registry.New(transport, registry.Config{Base: "https://registry.test", Limit: 10, Timeout: time.Minute, Body: 10485760}), Secrets: secretstest.NewMemory(),
	}, connectors.Limits{Tools: 200, Text: 16384, Definitions: 262144},
		connectors.SignInConfig{Timeout: time.Minute, Step: time.Minute, Tell: func(context.Context, string) {}})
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

func TestTheStoreKeepsTheDeepestSchemaGoDecodes(t *testing.T) {
	t.Parallel()
	store := connectorspg.New(migratedPool(t))
	if err := store.Add(t.Context(), connectors.Connector{ID: "srv", Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http"}); err != nil {
		t.Fatal(err)
	}
	nested := func(levels int) json.RawMessage {
		return json.RawMessage(`{"type":"object","a":` + strings.Repeat("[", levels-1) + strings.Repeat("]", levels-1) + `}`)
	}
	var v any
	if err := json.Unmarshal(nested(10000), &v); err != nil {
		t.Fatalf("Go's decoder refuses 10000 levels: %v", err)
	}
	if err := json.Unmarshal(nested(10001), &v); err == nil {
		t.Fatal("Go's decoder takes 10001 levels, want its bound to be 10000")
	}
	schema := nested(10000)

	if err := store.SetTools(t.Context(), "srv", []connectors.Tool{{Name: "deep", InputSchema: schema, State: connectors.Asks}}); err != nil {
		t.Fatalf("SetTools returned %v", err)
	}
	tools, err := store.Tools(t.Context(), "srv")
	if err != nil || len(tools) != 1 || string(tools[0].InputSchema) != string(schema) {
		t.Fatalf("the store holds %d tools, %v; want the deep schema whole", len(tools), err)
	}
}
