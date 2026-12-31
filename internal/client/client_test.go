package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	clientv1 "github.com/duq-ecosystem/duq/internal/gen/duq/client/v1"
	"github.com/duq-ecosystem/duq/internal/gen/duq/client/v1/clientv1connect"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Pipeline: An action without a method fails the tests
// Pipeline: The handlers reach no store
func TestPipelineActionsAndMethodsArePaired(t *testing.T) {
	t.Parallel()
	// D-2 pairing table: ClientService RPC -> Manager/Engines action method.
	want := map[string]string{
		"ListConnectors":     "Manager.List",
		"SearchConnectors":   "Manager.Search",
		"Connect":            "Manager.Connect",
		"GiveKey":            "Manager.Key",
		"SetTools":           "Manager.SetTools",
		"RefreshConnector":   "Manager.Refresh",
		"RemoveConnector":    "Manager.Remove",
		"GetEngine":          "Engines.Current",
		"GetEngineQuota":     "EngineQuotaReader.Quota",
		"SwitchEngine":       "Engines.Switch",
		"GetStatus":          "StatusReader.Status",
		"ListActivity":       "StatusReader.Activity",
		"WatchActivity":      "StatusReader.WatchActivity",
		"GetTurnMedia":       "StatusReader.TurnMedia",
		"SendMessage":        "Messenger.SendMessage",
		"CreateNodeInvite":   "NodeActions.Invite",
		"RenameNode":         "NodeActions.Rename",
		"UpgradeNode":        "NodeActions.Upgrade",
		"RemoveNode":         "NodeActions.Remove",
		"ListNodeTransfers":  "NodeTransfers.ListTransfers",
		"CancelNodeTransfer": "NodeTransfers.CancelTransfer",
		"GetTelemetry":       "TelemetryReader.Telemetry",
		"ListSkills":         "SkillActions.List",
		"GetSkill":           "SkillActions.Get",
		"SaveSkill":          "SkillActions.Save",
		"DeleteSkill":        "SkillActions.Delete",
	}

	svc := clientv1.File_duq_client_v1_client_proto.Services().ByName("ClientService")
	if svc == nil {
		t.Fatal("ClientService descriptor not found")
	}
	methods := svc.Methods()
	if methods.Len() != len(want) {
		t.Fatalf("ClientService has %d methods, pairing table has %d", methods.Len(), len(want))
	}
	for i := range methods.Len() {
		name := string(methods.Get(i).Name())
		if _, ok := want[name]; !ok {
			t.Errorf("ClientService method %q has no entry in pairing table", name)
		}
	}

	// Lifecycle/adapter methods on *manager.Manager that are not ClientService actions.
	nonActions := map[string]bool{"Start": true, "Close": true, "Commands": true}
	mgrType := reflect.TypeFor[*manager.Manager]()
	var mgrActions []string
	for m := range mgrType.Methods() {
		if !nonActions[m.Name] {
			mgrActions = append(mgrActions, "Manager."+m.Name)
		}
	}
	engType := reflect.TypeFor[*enginecommand.Engines]()
	for m := range engType.Methods() {
		mgrActions = append(mgrActions, "Engines."+m.Name)
	}
	statusType := reflect.TypeFor[client.StatusReader]()
	for m := range statusType.Methods() {
		mgrActions = append(mgrActions, "StatusReader."+m.Name)
	}
	msgType := reflect.TypeFor[client.Messenger]()
	for m := range msgType.Methods() {
		mgrActions = append(mgrActions, "Messenger."+m.Name)
	}
	nodeType := reflect.TypeFor[client.NodeActions]()
	for m := range nodeType.Methods() {
		mgrActions = append(mgrActions, "NodeActions."+m.Name)
	}
	transferType := reflect.TypeFor[client.NodeTransfers]()
	for m := range transferType.Methods() {
		mgrActions = append(mgrActions, "NodeTransfers."+m.Name)
	}
	telType := reflect.TypeFor[client.TelemetryReader]()
	for m := range telType.Methods() {
		mgrActions = append(mgrActions, "TelemetryReader."+m.Name)
	}
	skillType := reflect.TypeFor[client.SkillActions]()
	for m := range skillType.Methods() {
		mgrActions = append(mgrActions, "SkillActions."+m.Name)
	}
	quotaType := reflect.TypeFor[client.EngineQuotaReader]()
	for m := range quotaType.Methods() {
		mgrActions = append(mgrActions, "EngineQuotaReader."+m.Name)
	}

	pairedActions := make(map[string]bool, len(want)+2)
	for _, a := range want {
		pairedActions[a] = true
	}
	// Sub-actions multiplexed onto existing ClientService RPCs via request flags.
	flagActions := map[string]string{
		"Manager.AddAccount":    "Connect",
		"Manager.RemoveAccount": "RemoveConnector",
	}
	for action, rpc := range flagActions {
		if _, ok := want[rpc]; !ok {
			t.Errorf("flag action %q pairs with unknown RPC %q", action, rpc)
		}
		pairedActions[action] = true
	}
	acctType := reflect.TypeFor[client.ConnectorAccountCommands]()
	for m := range acctType.Methods() {
		if _, ok := flagActions["Manager."+m.Name]; !ok {
			t.Errorf("ConnectorAccountCommands.%s has no ClientService flag pairing", m.Name)
		}
	}
	for _, a := range mgrActions {
		if !pairedActions[a] {
			t.Errorf("action %q has no ClientService method", a)
		}
	}
	for rpc, a := range want {
		if !slices.Contains(mgrActions, a) {
			t.Errorf("RPC %q pairs with missing action %q", rpc, a)
		}
	}
}

type fixture struct {
	store    *connectorstest.Store
	secrets  secrets.Store
	servers  *connectorstest.Servers
	mgr      *manager.Manager
	engines  *enginecommand.Engines
	client   clientv1connect.ClientServiceClient
	switched []string
}

func newFixture(t *testing.T, auth func(context.Context, string) error) *fixture {
	t.Helper()
	store := connectorstest.New()
	sec := store.Secrets()
	servers := connectorstest.NewServers()
	servers.Serve("https://srv.test/mcp", connectorstest.Server{
		Tools: []connectors.Definition{
			{Name: "x", InputSchema: json.RawMessage(`{"type":"object"}`)},
			{Name: "y", InputSchema: json.RawMessage(`{"type":"object"}`)},
		},
	})
	mgr := manager.New(manager.Dependencies{
		Store:     store,
		Decisions: store,
		Servers:   servers,
		Registry:  &connectorstest.Registry{},
		Catalog: func(context.Context) ([]connectors.Connector, error) {
			return []connectors.Connector{{
				Name: "srv", Title: "Srv", Description: "Test server", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP,
			}}, nil
		},
		Keys:    sec,
		SignIns: manager.NewSignIns(t.Context()),
		Return:  &connectorstest.Return{},
		Notify:  func(context.Context, string) {},
	}, manager.Config{HubURL: "https://duq.example", SignInStart: time.Second, SignInTimeout: 5 * time.Second, Text: 16384})

	f := &fixture{store: store, secrets: sec, servers: servers, mgr: mgr}
	f.engines = enginecommand.NewEngines("native", []string{"native", "claude"}, func(_ context.Context, _, eng string) error {
		f.switched = append(f.switched, eng)
		return nil
	})
	if auth == nil {
		auth = func(context.Context, string) error { return nil }
	}
	path, handler := client.Handler(mgr, mgr, f.engines, stubStatus{}, stubNodeActions{}, auth)
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	f.client = clientv1connect.NewClientServiceClient(
		roundTripClient(mux),
		"http://client.test",
	)
	return f
}

type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

func roundTripClient(h http.Handler) *http.Client {
	return &http.Client{Transport: handlerTransport{h: h}}
}

func runCommand(t *testing.T, cmds []command.Command, name string, words ...string) string {
	t.Helper()
	for _, c := range cmds {
		if c.Name() == name {
			var out string
			if err := c.Run(t.Context(), command.Call{
				ID:    "cmd:1",
				Words: words,
				Reply: func(_ context.Context, r command.Reply) { out = r.Text },
			}); err != nil {
				t.Fatalf("cmd %s: %v", name, err)
			}
			return out
		}
	}
	t.Fatalf("command %q not found", name)
	return ""
}

// Pipeline: The three ways leave the same state
func TestPipelineThreeWaysLeaveTheSameState(t *testing.T) {
	t.Parallel()
	// 1. Command path
	fCmd := newFixture(t, nil)
	runCommand(t, fCmd.mgr.Commands(), "connect", "srv")
	runCommand(t, fCmd.mgr.Commands(), "connectors", "srv", "x", "free")
	cmdList := runCommand(t, fCmd.mgr.Commands(), "connectors")

	// 2. Tool path
	fTool := newFixture(t, nil)
	src, err := manager.NewProvider(fTool.mgr)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := src.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	findTool := func(name string) tools.Tool {
		for _, tl := range listed {
			if tl.Name == name {
				return tl
			}
		}
		t.Fatalf("tool %q not found", name)
		return tools.Tool{}
	}
	_, frozenConn, _, err := findTool("connectors_connect").Card(t.Context(), json.RawMessage(`{"server":"srv"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := findTool("connectors_connect").Call(t.Context(), frozenConn); err != nil {
		t.Fatal(err)
	}
	_, frozenSet, _, err := findTool("connectors_set_tools").Card(t.Context(), json.RawMessage(`{"connector":"srv","tools":["x"],"state":"free"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := findTool("connectors_set_tools").Call(t.Context(), frozenSet); err != nil {
		t.Fatal(err)
	}

	// 3. ClientService RPC path
	fRPC := newFixture(t, nil)
	if _, err := fRPC.client.Connect(t.Context(), connect.NewRequest(&clientv1.ConnectRequest{Server: "srv"})); err != nil {
		t.Fatal(err)
	}
	if _, err := fRPC.client.SetTools(t.Context(), connect.NewRequest(&clientv1.SetToolsRequest{
		Connector: "srv", Tools: []string{"x"}, State: "free",
	})); err != nil {
		t.Fatal(err)
	}

	s1, err := fCmd.store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s2, err := fTool.store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s3, err := fRPC.store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(s1) != 1 || len(s2) != 1 || len(s3) != 1 {
		t.Fatalf("store lengths = %d, %d, %d; want 1", len(s1), len(s2), len(s3))
	}
	if s1[0].Connector.Name != s2[0].Connector.Name || s1[0].Connector.Name != s3[0].Connector.Name ||
		!reflect.DeepEqual(s1[0].States, s2[0].States) || !reflect.DeepEqual(s1[0].States, s3[0].States) {
		t.Fatalf("states differ: cmd=%+v tool=%+v rpc=%+v", s1[0].States, s2[0].States, s3[0].States)
	}

	// Pipeline: A method changes what a command shows
	rpcShown := runCommand(t, fRPC.mgr.Commands(), "connectors")
	if rpcShown != cmdList || !strings.Contains(rpcShown, "x: free") {
		t.Fatalf("command after RPC = %q, want %q", rpcShown, cmdList)
	}

	// Pipeline: A refusal is told as the action tells it
	cmdRefusal := runCommand(t, fCmd.mgr.Commands(), "connectors", "remove", "nothing")
	_, rpcErr := fRPC.client.RemoveConnector(t.Context(), connect.NewRequest(&clientv1.RemoveConnectorRequest{Connector: "nothing"}))
	if connect.CodeOf(rpcErr) != connect.CodeFailedPrecondition || !strings.Contains(rpcErr.Error(), cmdRefusal) {
		t.Fatalf("RemoveConnector(nothing) = %v, want failed_precondition with %q", rpcErr, cmdRefusal)
	}
}

// Pipeline: The launch data decides
func TestPipelineLaunchDataDecides(t *testing.T) {
	t.Parallel()
	f := newFixture(t, func(_ context.Context, authHeader string) error {
		if authHeader != "tma valid-owner" {
			return errors.New("unauthorized")
		}
		return nil
	})

	// Valid owner launch data succeeds.
	req := connect.NewRequest(&clientv1.ListConnectorsRequest{})
	req.Header().Set("Authorization", "tma valid-owner")
	if _, err := f.client.ListConnectors(t.Context(), req); err != nil {
		t.Fatalf("valid owner call failed: %v", err)
	}

	// Missing, stranger, wrong token, or expired launch data all return unauthenticated.
	for _, hdr := range []string{"", "tma stranger", "tma wrong-token", "tma expired"} {
		bad := connect.NewRequest(&clientv1.ConnectRequest{Server: "srv"})
		if hdr != "" {
			bad.Header().Set("Authorization", hdr)
		}
		_, err := f.client.Connect(t.Context(), bad)
		if connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Errorf("header %q: code = %v, want unauthenticated", hdr, connect.CodeOf(err))
		}
	}
	list, err := f.store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("unauthenticated calls mutated store: %+v", list)
	}
}

type failingQueries struct{ err error }

func (q failingQueries) List(context.Context) ([]connectors.ConnectorStatus, error) {
	return nil, q.err
}
func (q failingQueries) Search(context.Context, string) ([]connectors.Offer, string, error) {
	return nil, "", q.err
}

type failingCommands struct{ err error }

func (c failingCommands) Connect(context.Context, string) (connectors.Outcome, error) {
	return connectors.Outcome{}, c.err
}
func (c failingCommands) Key(context.Context, string, string) (connectors.Outcome, error) {
	return connectors.Outcome{}, c.err
}
func (c failingCommands) SetTools(context.Context, string, []string, string) (connectors.Connector, int, error) {
	return connectors.Connector{}, 0, c.err
}
func (c failingCommands) Refresh(context.Context, string) (connectors.Outcome, error) {
	return connectors.Outcome{}, c.err
}
func (c failingCommands) Remove(context.Context, string) (connectors.Connector, error) {
	return connectors.Connector{}, c.err
}

type failingEngines struct{ err error }

func (e failingEngines) Current() (string, []string)                  { return "native", []string{"native"} }
func (e failingEngines) Switch(context.Context, string, string) error { return e.err }

type stubQueries struct {
	list []connectors.ConnectorStatus
}

func (q stubQueries) List(context.Context) ([]connectors.ConnectorStatus, error) { return q.list, nil }
func (q stubQueries) Search(context.Context, string) ([]connectors.Offer, string, error) {
	return []connectors.Offer{{Name: "pkg", Title: "Pkg", Package: "npx pkg", NeedsKey: true, Checked: true}}, "warn", nil
}

func TestClientServiceAllMethods(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)

	// SearchConnectors
	sr, err := f.client.SearchConnectors(t.Context(), connect.NewRequest(&clientv1.SearchConnectorsRequest{Query: "srv"}))
	if err != nil || len(sr.Msg.GetOffers()) != 1 || sr.Msg.GetOffers()[0].GetName() != "srv" {
		t.Fatalf("SearchConnectors = (%+v, %v), want srv offer", sr, err)
	}

	// Connect + ListConnectors
	if _, err := f.client.Connect(t.Context(), connect.NewRequest(&clientv1.ConnectRequest{Server: "srv"})); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	lr, err := f.client.ListConnectors(t.Context(), connect.NewRequest(&clientv1.ListConnectorsRequest{}))
	if err != nil || len(lr.Msg.GetConnectors()) != 1 || lr.Msg.GetConnectors()[0].GetName() != "srv" {
		t.Fatalf("ListConnectors = (%+v, %v), want 1 srv", lr, err)
	}

	// RefreshConnector
	rr, err := f.client.RefreshConnector(t.Context(), connect.NewRequest(&clientv1.RefreshConnectorRequest{Connector: "srv"}))
	if err != nil || rr.Msg.GetOutcome().GetConnector().GetName() != "srv" {
		t.Fatalf("RefreshConnector = (%+v, %v)", rr, err)
	}

	// GiveKey on unknown connector returns refusal
	_, keyErr := f.client.GiveKey(t.Context(), connect.NewRequest(&clientv1.GiveKeyRequest{Connector: "missing", Key: "k"}))
	if connect.CodeOf(keyErr) != connect.CodeFailedPrecondition {
		t.Fatalf("GiveKey(missing) code = %v, want failed_precondition", connect.CodeOf(keyErr))
	}

	// GetEngine + SwitchEngine
	ge, err := f.client.GetEngine(t.Context(), connect.NewRequest(&clientv1.GetEngineRequest{}))
	if err != nil || ge.Msg.GetCurrent() != "native" || len(ge.Msg.GetNames()) != 2 {
		t.Fatalf("GetEngine = (%+v, %v)", ge, err)
	}
	if _, err := f.client.SwitchEngine(t.Context(), connect.NewRequest(&clientv1.SwitchEngineRequest{Name: "claude"})); err != nil {
		t.Fatalf("SwitchEngine: %v", err)
	}
	if len(f.switched) != 1 || f.switched[0] != "claude" {
		t.Fatalf("switched = %v, want [claude]", f.switched)
	}

	// Package connector status mapping (Place + Left tools)
	p, h := client.Handler(stubQueries{list: []connectors.ConnectorStatus{{
		Connector: connectors.Connector{
			Name:    "pkg",
			Title:   "Pkg",
			Package: &connectors.Package{Type: connectors.NPM, Identifier: "@org/pkg"},
		},
		State: "connected",
		Tools: []connectors.ToolStatus{{Name: "t1", State: "free"}},
		Left:  []connectors.LeftTool{{Name: "t2", Why: "bad schema"}},
	}}}, f.mgr, f.engines, nil, stubNodeActions{}, func(context.Context, string) error { return nil })
	mux := http.NewServeMux()
	mux.Handle(p, h)
	sc := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")
	sl, err := sc.ListConnectors(t.Context(), connect.NewRequest(&clientv1.ListConnectorsRequest{}))
	if err != nil || sl.Msg.GetConnectors()[0].GetPlace() != "@org/pkg" || len(sl.Msg.GetConnectors()[0].GetLeft()) != 1 {
		t.Fatalf("stub ListConnectors = (%+v, %v)", sl, err)
	}
	ss, err := sc.SearchConnectors(t.Context(), connect.NewRequest(&clientv1.SearchConnectorsRequest{Query: "pkg"}))
	if err != nil || ss.Msg.GetWarning() != "warn" || !ss.Msg.GetOffers()[0].GetNeedsKey() {
		t.Fatalf("stub SearchConnectors = (%+v, %v)", ss, err)
	}
}

func TestClientServiceErrorMapping(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	p, h := client.Handler(failingQueries{err: boom}, failingCommands{err: boom}, failingEngines{err: boom}, failingStatus{err: boom}, stubNodeActions{}, func(context.Context, string) error { return nil })
	mux := http.NewServeMux()
	mux.Handle(p, h)
	c := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")

	calls := []func() error{
		func() error {
			_, err := c.ListConnectors(t.Context(), connect.NewRequest(&clientv1.ListConnectorsRequest{}))
			return err
		},
		func() error {
			_, err := c.SearchConnectors(t.Context(), connect.NewRequest(&clientv1.SearchConnectorsRequest{}))
			return err
		},
		func() error {
			_, err := c.Connect(t.Context(), connect.NewRequest(&clientv1.ConnectRequest{}))
			return err
		},
		func() error {
			_, err := c.GiveKey(t.Context(), connect.NewRequest(&clientv1.GiveKeyRequest{}))
			return err
		},
		func() error {
			_, err := c.SetTools(t.Context(), connect.NewRequest(&clientv1.SetToolsRequest{}))
			return err
		},
		func() error {
			_, err := c.RefreshConnector(t.Context(), connect.NewRequest(&clientv1.RefreshConnectorRequest{}))
			return err
		},
		func() error {
			_, err := c.RemoveConnector(t.Context(), connect.NewRequest(&clientv1.RemoveConnectorRequest{}))
			return err
		},
		func() error {
			_, err := c.SwitchEngine(t.Context(), connect.NewRequest(&clientv1.SwitchEngineRequest{}))
			return err
		},
		func() error {
			_, err := c.GetStatus(t.Context(), connect.NewRequest(&clientv1.GetStatusRequest{}))
			return err
		},
		func() error {
			_, err := c.ListActivity(t.Context(), connect.NewRequest(&clientv1.ListActivityRequest{}))
			return err
		},
		func() error {
			stream, err := c.WatchActivity(t.Context(), connect.NewRequest(&clientv1.WatchActivityRequest{}))
			if err != nil {
				return err
			}
			stream.Receive()
			sErr := stream.Err()
			if cErr := stream.Close(); cErr != nil {
				return cErr
			}
			return sErr
		},
	}
	for i, call := range calls {
		if err := call(); connect.CodeOf(err) != connect.CodeInternal {
			t.Errorf("call %d: code = %v, want internal", i, connect.CodeOf(err))
		}
	}
}

type stubStatus struct{}

func (stubStatus) Status(context.Context) (client.SystemStatus, error) {
	return client.SystemStatus{
		Version:      "0.3.7.0",
		Engine:       "native",
		Engines:      []string{"native", "claude"},
		Models:       []client.ModelTier{{Level: "default", Model: "deepseek-chat"}},
		Channels:     []string{"telegram"},
		VoiceEnabled: true,
		VoiceHealthy: true,
		Nodes: []client.NodeStatus{
			{ID: "uuid-laptop", Name: "laptop", Description: "Ноутбук в кабинете", Connected: true, Voice: true, Version: "0.3.7.0"},
			{ID: "uuid-server", Name: "server", Connected: true, Voice: false, Version: "0.3.7.0"},
		},
	}, nil
}

func (stubStatus) Activity(_ context.Context, limit int, convOnly bool) ([]client.ActivityItem, error) {
	ch := "Telegram"
	mod := "text"
	if convOnly {
		ch = "Ноутбук"
		mod = "voice"
	}
	return []client.ActivityItem{{
		Turn:     12,
		At:       "2026-12-24T15:00:00Z",
		Kind:     "message",
		Input:    "hello",
		Answer:   "hi:" + strconv.Itoa(limit),
		Outcome:  "delivered",
		Channel:  ch,
		Modality: mod,
	}}, nil
}

func (s stubStatus) WatchActivity(ctx context.Context, limit int, convOnly bool, send func([]client.ActivityItem) error) error {
	items, err := s.Activity(ctx, limit, convOnly)
	if err != nil {
		return err
	}
	return send(items)
}

func (stubStatus) TurnMedia(_ context.Context, turn int64, index int) (client.MediaBlob, error) {
	if turn != 12 || index != 0 {
		return client.MediaBlob{}, client.ErrMediaNotFound
	}
	return client.MediaBlob{Name: "pic.png", MimeType: "image/png", Data: []byte("png-bytes")}, nil
}

type failingStatus struct{ err error }

func (f failingStatus) Status(context.Context) (client.SystemStatus, error) {
	return client.SystemStatus{}, f.err
}

func (f failingStatus) Activity(context.Context, int, bool) ([]client.ActivityItem, error) {
	return nil, f.err
}

func (f failingStatus) WatchActivity(context.Context, int, bool, func([]client.ActivityItem) error) error {
	return f.err
}

func (f failingStatus) TurnMedia(context.Context, int64, int) (client.MediaBlob, error) {
	return client.MediaBlob{}, f.err
}

func TestClientServiceStatusAndActivity(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)
	st, err := f.client.GetStatus(t.Context(), connect.NewRequest(&clientv1.GetStatusRequest{}))
	if err != nil || st.Msg.GetVersion() != "0.3.7.0" || !st.Msg.GetVoiceEnabled() || !st.Msg.GetVoiceHealthy() || len(st.Msg.GetModels()) != 1 || len(st.Msg.GetNodes()) != 2 {
		t.Fatalf("GetStatus = (%+v, %v)", st, err)
	}
	if st.Msg.GetNodes()[0].GetId() != "uuid-laptop" || st.Msg.GetNodes()[0].GetDescription() != "Ноутбук в кабинете" {
		t.Fatalf("GetStatus node[0] = %+v, want id & description", st.Msg.GetNodes()[0])
	}
	for _, tc := range []struct {
		req  int32
		want string
	}{{0, "hi:20"}, {1, "hi:1"}, {50, "hi:50"}, {51, "hi:20"}} {
		res, lErr := f.client.ListActivity(t.Context(), connect.NewRequest(&clientv1.ListActivityRequest{Limit: tc.req}))
		if lErr != nil || len(res.Msg.GetItems()) != 1 || res.Msg.GetItems()[0].GetAnswer() != tc.want {
			t.Fatalf("ListActivity(limit=%d) = (%+v, %v), want %q", tc.req, res, lErr, tc.want)
		}
	}
	act, err := f.client.ListActivity(t.Context(), connect.NewRequest(&clientv1.ListActivityRequest{Limit: 0, ConversationOnly: true}))
	if err != nil || len(act.Msg.GetItems()) != 1 || act.Msg.GetItems()[0].GetOutcome() != "delivered" ||
		act.Msg.GetItems()[0].GetChannel() != "Ноутбук" || act.Msg.GetItems()[0].GetModality() != "voice" {
		t.Fatalf("ListActivity = (%+v, %v)", act, err)
	}

	stream, err := f.client.WatchActivity(t.Context(), connect.NewRequest(&clientv1.WatchActivityRequest{Limit: 10, ConversationOnly: true}))
	if err != nil {
		t.Fatalf("WatchActivity: %v", err)
	}
	if !stream.Receive() || len(stream.Msg().GetItems()) != 1 || stream.Msg().GetItems()[0].GetChannel() != "Ноутбук" {
		t.Fatalf("WatchActivity first msg = (%v, %v, %v)", stream.Msg(), stream.Err(), err)
	}
	if cErr := stream.Close(); cErr != nil {
		t.Fatalf("stream.Close: %v", cErr)
	}

	// Streaming handler enforces Authorization header just like unary RPCs.
	fAuth := newFixture(t, func(_ context.Context, authHeader string) error {
		if authHeader != "tma valid-owner" {
			return errors.New("unauthorized")
		}
		return nil
	})
	badStream, err := fAuth.client.WatchActivity(t.Context(), connect.NewRequest(&clientv1.WatchActivityRequest{}))
	if err == nil {
		if badStream.Receive() {
			t.Fatal("expected unauthenticated WatchActivity stream to fail")
		}
		if connect.CodeOf(badStream.Err()) != connect.CodeUnauthenticated {
			t.Fatalf("WatchActivity(unauth) code = %v, want unauthenticated", connect.CodeOf(badStream.Err()))
		}
		if cErr := badStream.Close(); cErr != nil {
			t.Fatalf("badStream.Close: %v", cErr)
		}
	}

	p, h := client.Handler(f.mgr, f.mgr, f.engines, nil, stubNodeActions{}, func(context.Context, string) error { return nil })
	mux := http.NewServeMux()
	mux.Handle(p, h)
	nc := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")
	if _, err := nc.GetStatus(t.Context(), connect.NewRequest(&clientv1.GetStatusRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("nil status GetStatus code = %v, want unimplemented", connect.CodeOf(err))
	}
	if _, err := nc.ListActivity(t.Context(), connect.NewRequest(&clientv1.ListActivityRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("nil status ListActivity code = %v, want unimplemented", connect.CodeOf(err))
	}
	nilWatch, err := nc.WatchActivity(t.Context(), connect.NewRequest(&clientv1.WatchActivityRequest{}))
	if err == nil {
		nilWatch.Receive()
		if connect.CodeOf(nilWatch.Err()) != connect.CodeUnimplemented {
			t.Errorf("nil status WatchActivity code = %v, want unimplemented", connect.CodeOf(nilWatch.Err()))
		}
		if cErr := nilWatch.Close(); cErr != nil {
			t.Fatal(cErr)
		}
	}

	// Client-canceled WatchActivity ends cleanly without an internal error.
	ctxCancel, cancel := context.WithCancel(t.Context())
	cancel()
	pc, hc := client.Handler(f.mgr, f.mgr, f.engines, canceledWatchStatus{}, stubNodeActions{}, func(context.Context, string) error { return nil })
	muxC := http.NewServeMux()
	muxC.Handle(pc, hc)
	cc := clientv1connect.NewClientServiceClient(roundTripClient(muxC), "http://client.test")
	cStream, err := cc.WatchActivity(ctxCancel, connect.NewRequest(&clientv1.WatchActivityRequest{}))
	if err == nil {
		cStream.Receive()
		if cStream.Err() != nil && connect.CodeOf(cStream.Err()) == connect.CodeInternal {
			t.Errorf("canceled WatchActivity returned CodeInternal: %v", cStream.Err())
		}
		if cErr := cStream.Close(); cErr != nil {
			t.Fatal(cErr)
		}
	}
}

type canceledWatchStatus struct{ stubStatus }

func (canceledWatchStatus) WatchActivity(ctx context.Context, _ int, _ bool, _ func([]client.ActivityItem) error) error {
	<-ctx.Done()
	return ctx.Err()
}

type stubNodeActions struct{}

func (stubNodeActions) Invite(_ context.Context, name, title, description string) (client.NodeInvite, error) {
	return client.NodeInvite{ID: "uuid-" + name, Name: name, Title: title, Description: description, InstallCommand: "curl -fsSL https://duq.example/node-install/tok | sh"}, nil
}

func (stubNodeActions) Rename(_ context.Context, name, title string, description *string) (client.NodeStatus, error) {
	var desc string
	if description != nil {
		desc = *description
	}
	return client.NodeStatus{ID: "uuid-" + name, Name: name, Title: title, Description: desc}, nil
}

func (stubNodeActions) Upgrade(context.Context, string, string) (string, error) { return "rev-2", nil }
func (stubNodeActions) Remove(context.Context, string) error                    { return nil }

// Pipeline: ClientService manages node invite, rename, upgrade, and removal
func TestPipelineClientServiceManagesNodeInviteRenameUpgradeAndRemoval(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)
	inv, err := f.client.CreateNodeInvite(t.Context(), connect.NewRequest(&clientv1.CreateNodeInviteRequest{Name: "pc", Title: "ПК", Description: "В кабинете"}))
	if err != nil || inv.Msg.GetName() != "pc" || inv.Msg.GetId() != "uuid-pc" || inv.Msg.GetDescription() != "В кабинете" || inv.Msg.GetInstallCommand() == "" {
		t.Fatalf("CreateNodeInvite = (%+v, %v)", inv, err)
	}
	desc := "На столе"
	ren, err := f.client.RenameNode(t.Context(), connect.NewRequest(&clientv1.RenameNodeRequest{Name: "pc", Title: "Гостиная", Description: &desc}))
	if err != nil || ren.Msg.GetNode().GetTitle() != "Гостиная" || ren.Msg.GetNode().GetDescription() != desc {
		t.Fatalf("RenameNode = (%+v, %v)", ren, err)
	}
	upg, err := f.client.UpgradeNode(t.Context(), connect.NewRequest(&clientv1.UpgradeNodeRequest{Name: "pc"}))
	if err != nil || upg.Msg.GetVersion() != "rev-2" {
		t.Fatalf("UpgradeNode = (%+v, %v)", upg, err)
	}
	if _, err := f.client.RemoveNode(t.Context(), connect.NewRequest(&clientv1.RemoveNodeRequest{Name: "pc"})); err != nil {
		t.Fatalf("RemoveNode = %v", err)
	}

	// Nil nodeActions returns Unimplemented; failing nodeActions maps errors cleanly.
	p, h := client.Handler(f.mgr, f.mgr, f.engines, nil, nil, func(context.Context, string) error { return nil })
	mux := http.NewServeMux()
	mux.Handle(p, h)
	nc := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")
	if _, err := nc.CreateNodeInvite(t.Context(), connect.NewRequest(&clientv1.CreateNodeInviteRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("nil nodeActions CreateNodeInvite = %v", connect.CodeOf(err))
	}
	if _, err := nc.RenameNode(t.Context(), connect.NewRequest(&clientv1.RenameNodeRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("nil nodeActions RenameNode = %v", connect.CodeOf(err))
	}
	if _, err := nc.UpgradeNode(t.Context(), connect.NewRequest(&clientv1.UpgradeNodeRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("nil nodeActions UpgradeNode = %v", connect.CodeOf(err))
	}
	if _, err := nc.RemoveNode(t.Context(), connect.NewRequest(&clientv1.RemoveNodeRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("nil nodeActions RemoveNode = %v", connect.CodeOf(err))
	}

	pErr, hErr := client.Handler(f.mgr, f.mgr, f.engines, nil, errNodeActions{}, func(context.Context, string) error { return nil })
	muxErr := http.NewServeMux()
	muxErr.Handle(pErr, hErr)
	ec := clientv1connect.NewClientServiceClient(roundTripClient(muxErr), "http://client.test")
	if _, err := ec.CreateNodeInvite(t.Context(), connect.NewRequest(&clientv1.CreateNodeInviteRequest{})); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("errNodeActions CreateNodeInvite = %v", connect.CodeOf(err))
	}
	if _, err := ec.RenameNode(t.Context(), connect.NewRequest(&clientv1.RenameNodeRequest{})); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("errNodeActions RenameNode = %v", connect.CodeOf(err))
	}
	if _, err := ec.UpgradeNode(t.Context(), connect.NewRequest(&clientv1.UpgradeNodeRequest{})); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("errNodeActions UpgradeNode = %v", connect.CodeOf(err))
	}
	if _, err := ec.RemoveNode(t.Context(), connect.NewRequest(&clientv1.RemoveNodeRequest{})); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("errNodeActions RemoveNode = %v", connect.CodeOf(err))
	}
}

type errNodeActions struct{}

func (errNodeActions) Invite(context.Context, string, string, string) (client.NodeInvite, error) {
	return client.NodeInvite{}, errors.New("bad invite")
}
func (errNodeActions) Rename(context.Context, string, string, *string) (client.NodeStatus, error) {
	return client.NodeStatus{}, errors.New("bad rename")
}
func (errNodeActions) Upgrade(context.Context, string, string) (string, error) {
	return "", errors.New("bad upgrade")
}
func (errNodeActions) Remove(context.Context, string) error { return errors.New("bad remove") }

type stubMessenger struct {
	auth string
	got  client.InboundMessage
	err  error
}

func (s *stubMessenger) SendMessage(ctx context.Context, msg client.InboundMessage) error {
	s.auth = client.AuthHeader(ctx)
	s.got = msg
	return s.err
}

func TestClientServiceMediaAndSendMessage(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)

	// GetTurnMedia success + NotFound + Unimplemented + Internal.
	gm, err := f.client.GetTurnMedia(t.Context(), connect.NewRequest(&clientv1.GetTurnMediaRequest{Turn: 12, Index: 0}))
	if err != nil || gm.Msg.GetName() != "pic.png" || gm.Msg.GetMimeType() != "image/png" || string(gm.Msg.GetData()) != "png-bytes" {
		t.Fatalf("GetTurnMedia = (%+v, %v)", gm, err)
	}
	if _, err := f.client.GetTurnMedia(t.Context(), connect.NewRequest(&clientv1.GetTurnMediaRequest{Turn: 99, Index: 0})); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("GetTurnMedia(missing) code = %v, want not_found", connect.CodeOf(err))
	}

	// SendMessage without Messenger returns Unimplemented.
	if _, err := f.client.SendMessage(t.Context(), connect.NewRequest(&clientv1.SendMessageRequest{Text: "hi"})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("nil messenger SendMessage code = %v, want unimplemented", connect.CodeOf(err))
	}

	msgr := &stubMessenger{}
	p, h := client.Handler(f.mgr, f.mgr, f.engines, failingStatus{err: errors.New("db fail")}, stubNodeActions{}, func(context.Context, string) error { return nil }, client.WithMessenger(msgr))
	mux := http.NewServeMux()
	mux.Handle(p, h)
	mc := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")

	if _, err := mc.GetTurnMedia(t.Context(), connect.NewRequest(&clientv1.GetTurnMediaRequest{Turn: 1, Index: 0})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("failing GetTurnMedia code = %v, want internal", connect.CodeOf(err))
	}

	req := connect.NewRequest(&clientv1.SendMessageRequest{
		Id:   "msg-1",
		Text: "check video",
		Attachments: []*clientv1.MessageAttachment{{
			Name:     "clip.mp4",
			MimeType: "video/mp4",
			Data:     []byte("mp4data"),
		}},
	})
	req.Header().Set("Authorization", "node laptop:abc")
	if _, err := mc.SendMessage(t.Context(), req); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if msgr.auth != "node laptop:abc" || msgr.got.ID != "msg-1" || msgr.got.Text != "check video" || len(msgr.got.Attachments) != 1 || string(msgr.got.Attachments[0].Data) != "mp4data" {
		t.Fatalf("messenger got auth=%q msg=%+v", msgr.auth, msgr.got)
	}

	msgr.err = connectors.ActionRefusalError{Text: "too big"}
	if _, err := mc.SendMessage(t.Context(), connect.NewRequest(&clientv1.SendMessageRequest{Text: "x"})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("refused SendMessage code = %v, want failed_precondition", connect.CodeOf(err))
	}
}

type stubTelemetryReader struct {
	snap client.TelemetrySnapshot
	err  error
}

func (s stubTelemetryReader) Telemetry(_ context.Context, window string) (client.TelemetrySnapshot, error) {
	if window == "bad" {
		return client.TelemetrySnapshot{}, client.ErrInvalidTelemetryWindow
	}
	if s.err != nil {
		return client.TelemetrySnapshot{}, s.err
	}
	snap := s.snap
	if window != "" {
		snap.Window = window
	}
	return snap, nil
}

// Pipeline: ClientService GetTelemetry delegates to TelemetryReader and rejects invalid windows
func TestPipelineClientServiceGetTelemetry(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)
	if _, err := f.client.GetTelemetry(t.Context(), connect.NewRequest(&clientv1.GetTelemetryRequest{Window: "24h"})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("nil telemetry GetTelemetry code = %v, want unimplemented", connect.CodeOf(err))
	}

	stub := stubTelemetryReader{
		snap: client.TelemetrySnapshot{
			Window:        "24h",
			GeneratedAt:   "2026-12-28T00:00:00Z",
			UptimeSeconds: 120,
			Turns: client.TurnTelemetry{
				Total: 5, Answered: 4, Silent: 0, Failed: 1, Compactions: 1,
				AvgDurationMs: 250, P95DurationMs: 500, MaxDurationMs: 500,
			},
			Tokens: client.TokenTelemetry{
				InputTokens: 1000, OutputTokens: 200, CacheReadTokens: 400,
				CacheCreationTokens: 120, ReasoningTokens: 45, UsageUnavailableCount: 2,
			},
			Tasks: []client.TaskTelemetry{{
				Task: "ui_task", Calls: 3, Errors: 1,
				InputTokens: 300, OutputTokens: 90, CacheReadTokens: 50,
				CacheCreationTokens: 20, ReasoningTokens: 10, UsageUnavailableCount: 1,
				AvgDurationMs: 140, P95DurationMs: 260, MaxDurationMs: 280,
			}},
			Engines: []client.EngineTelemetry{{
				Engine: "native", Level: "default", Calls: 5, Errors: 1,
				InputTokens: 1000, OutputTokens: 200, CacheReadTokens: 400,
				CacheCreationTokens: 120, ReasoningTokens: 45, UsageUnavailableCount: 2,
				AvgDurationMs: 200,
			}},
			Tools: []client.ToolTelemetry{{
				Name: "journal", Calls: 2, Errors: 0, AvgDurationMs: 12, P95DurationMs: 17, MaxDurationMs: 18,
			}},
			DroppedSpans: 4,
			DroppedUsage: 1,
			Failures: []client.TelemetryFailure{{
				Turn: 42, At: "2026-12-28T00:00:00Z", Kind: "message", Category: "engine", Message: "boom",
			}},
			Spans: []client.TelemetrySpan{{
				TraceID: "0123456789abcdef0123456789abcdef", SpanID: "0123456789abcdef",
				Name: "duq.engine.step", StartedAt: "2026-12-28T00:00:00Z", DurationMs: 200,
				Status: "ok", Attributes: map[string]string{"gen_ai.system": "native"},
			}},
		},
	}
	p, h := client.Handler(
		f.mgr, f.mgr, f.engines, stubStatus{}, stubNodeActions{},
		func(_ context.Context, auth string) error {
			if auth != "tma ok" {
				return errors.New("unauthorized")
			}
			return nil
		},
		client.WithTelemetry(stub),
	)
	mux := http.NewServeMux()
	mux.Handle(p, h)
	tc := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")

	if _, err := tc.GetTelemetry(t.Context(), connect.NewRequest(&clientv1.GetTelemetryRequest{Window: "24h"})); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("unauthenticated GetTelemetry code = %v, want unauthenticated", connect.CodeOf(err))
	}

	req := connect.NewRequest(&clientv1.GetTelemetryRequest{Window: "24h"})
	req.Header().Set("Authorization", "tma ok")
	resp, err := tc.GetTelemetry(t.Context(), req)
	if err != nil {
		t.Fatalf("GetTelemetry(24h): %v", err)
	}
	msg := resp.Msg
	if msg.GetWindow() != "24h" || msg.GetUptimeSeconds() != 120 || msg.GetTurns().GetTotal() != 5 ||
		msg.GetTokens().GetCacheReadTokens() != 400 || msg.GetTokens().GetCacheCreationTokens() != 120 ||
		msg.GetTokens().GetReasoningTokens() != 45 || msg.GetTokens().GetUsageUnavailableCount() != 2 ||
		msg.GetDroppedSpans() != 4 || msg.GetDroppedUsage() != 1 ||
		len(msg.GetTasks()) != 1 || msg.GetTasks()[0].GetP95DurationMs() != 260 ||
		len(msg.GetEngines()) != 1 || msg.GetEngines()[0].GetCacheCreationTokens() != 120 ||
		msg.GetEngines()[0].GetReasoningTokens() != 45 || msg.GetEngines()[0].GetUsageUnavailableCount() != 2 ||
		len(msg.GetTools()) != 1 || msg.GetTools()[0].GetP95DurationMs() != 17 ||
		len(msg.GetFailures()) != 1 || len(msg.GetSpans()) != 1 {
		t.Fatalf("GetTelemetry(24h) = %+v", msg)
	}

	badReq := connect.NewRequest(&clientv1.GetTelemetryRequest{Window: "bad"})
	badReq.Header().Set("Authorization", "tma ok")
	if _, err := tc.GetTelemetry(t.Context(), badReq); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("GetTelemetry(bad) code = %v, want invalid_argument", connect.CodeOf(err))
	}
}

type stubSkillActions struct {
	skills map[string]client.Skill
	err    error
}

func (s *stubSkillActions) List(context.Context) ([]client.SkillSummary, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := make([]client.SkillSummary, 0, len(s.skills))
	for _, sk := range s.skills {
		refs := make([]string, 0, len(sk.References))
		for k := range sk.References {
			refs = append(refs, k)
		}
		slices.Sort(refs)
		out = append(out, client.SkillSummary{
			Name:        sk.Name,
			Description: sk.Description,
			References:  refs,
			CreatedAt:   sk.CreatedAt,
			UpdatedAt:   sk.UpdatedAt,
		})
	}
	slices.SortFunc(out, func(a, b client.SkillSummary) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (s *stubSkillActions) Get(_ context.Context, name string) (client.Skill, error) {
	if s.err != nil {
		return client.Skill{}, s.err
	}
	sk, ok := s.skills[name]
	if !ok {
		return client.Skill{}, client.ErrSkillNotFound
	}
	return sk, nil
}

func (s *stubSkillActions) Save(_ context.Context, sk client.Skill) (client.Skill, error) {
	if s.err != nil {
		return client.Skill{}, s.err
	}
	if sk.Name == "" || sk.Name == "INVALID" {
		return client.Skill{}, client.ErrInvalidSkill
	}
	sk.CreatedAt = "2026-12-30T00:00:00Z"
	sk.UpdatedAt = "2026-12-30T00:01:00Z"
	s.skills[sk.Name] = sk
	return sk, nil
}

func (s *stubSkillActions) Delete(_ context.Context, name string) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	if _, ok := s.skills[name]; !ok {
		return false, client.ErrSkillNotFound
	}
	delete(s.skills, name)
	return true, nil
}

// Pipeline: ClientService skill RPCs delegate to SkillActions and map validation and not-found errors
func TestPipelineClientServiceSkillRPCs(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)

	if _, err := f.client.ListSkills(t.Context(), connect.NewRequest(&clientv1.ListSkillsRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("nil skills ListSkills code = %v, want unimplemented", connect.CodeOf(err))
	}
	if _, err := f.client.GetSkill(t.Context(), connect.NewRequest(&clientv1.GetSkillRequest{Name: "x"})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("nil skills GetSkill code = %v, want unimplemented", connect.CodeOf(err))
	}
	if _, err := f.client.SaveSkill(t.Context(), connect.NewRequest(&clientv1.SaveSkillRequest{Name: "x"})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("nil skills SaveSkill code = %v, want unimplemented", connect.CodeOf(err))
	}
	if _, err := f.client.DeleteSkill(t.Context(), connect.NewRequest(&clientv1.DeleteSkillRequest{Name: "x"})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("nil skills DeleteSkill code = %v, want unimplemented", connect.CodeOf(err))
	}

	stub := &stubSkillActions{skills: map[string]client.Skill{}}
	p, h := client.Handler(
		f.mgr, f.mgr, f.engines, stubStatus{}, stubNodeActions{},
		func(context.Context, string) error { return nil },
		client.WithSkills(stub),
	)
	mux := http.NewServeMux()
	mux.Handle(p, h)
	sc := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")

	saved, err := sc.SaveSkill(t.Context(), connect.NewRequest(&clientv1.SaveSkillRequest{
		Name:        "weekly-digest",
		Description: "Summarize weekly notes",
		Content:     "---\nname: weekly-digest\ndescription: Summarize weekly notes\n---\n\nSteps.",
		References:  map[string]string{"references/format.md": "# Format"},
	}))
	if err != nil || saved.Msg.GetSkill().GetName() != "weekly-digest" || saved.Msg.GetSkill().GetReferences()["references/format.md"] != "# Format" {
		t.Fatalf("SaveSkill = (%+v, %v)", saved, err)
	}

	listed, err := sc.ListSkills(t.Context(), connect.NewRequest(&clientv1.ListSkillsRequest{}))
	if err != nil || len(listed.Msg.GetSkills()) != 1 || listed.Msg.GetSkills()[0].GetName() != "weekly-digest" || !slices.Equal(listed.Msg.GetSkills()[0].GetReferences(), []string{"references/format.md"}) {
		t.Fatalf("ListSkills = (%+v, %v)", listed, err)
	}

	got, err := sc.GetSkill(t.Context(), connect.NewRequest(&clientv1.GetSkillRequest{Name: "weekly-digest"}))
	if err != nil || got.Msg.GetSkill().GetDescription() != "Summarize weekly notes" || !strings.Contains(got.Msg.GetSkill().GetContent(), "Steps.") {
		t.Fatalf("GetSkill = (%+v, %v)", got, err)
	}

	if _, err := sc.SaveSkill(t.Context(), connect.NewRequest(&clientv1.SaveSkillRequest{Name: "INVALID"})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("SaveSkill(INVALID) code = %v, want invalid_argument", connect.CodeOf(err))
	}
	if _, err := sc.GetSkill(t.Context(), connect.NewRequest(&clientv1.GetSkillRequest{Name: "missing"})); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("GetSkill(missing) code = %v, want not_found", connect.CodeOf(err))
	}
	if _, err := sc.DeleteSkill(t.Context(), connect.NewRequest(&clientv1.DeleteSkillRequest{Name: "missing"})); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("DeleteSkill(missing) code = %v, want not_found", connect.CodeOf(err))
	}

	del, err := sc.DeleteSkill(t.Context(), connect.NewRequest(&clientv1.DeleteSkillRequest{Name: "weekly-digest"}))
	if err != nil || !del.Msg.GetDeleted() {
		t.Fatalf("DeleteSkill = (%+v, %v)", del, err)
	}

	stub.err = errors.New("db down")
	if _, err := sc.ListSkills(t.Context(), connect.NewRequest(&clientv1.ListSkillsRequest{})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("failing ListSkills code = %v, want internal", connect.CodeOf(err))
	}
	if _, err := sc.GetSkill(t.Context(), connect.NewRequest(&clientv1.GetSkillRequest{Name: "weekly-digest"})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("failing GetSkill code = %v, want internal", connect.CodeOf(err))
	}
	if _, err := sc.SaveSkill(t.Context(), connect.NewRequest(&clientv1.SaveSkillRequest{Name: "weekly-digest"})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("failing SaveSkill code = %v, want internal", connect.CodeOf(err))
	}
	if _, err := sc.DeleteSkill(t.Context(), connect.NewRequest(&clientv1.DeleteSkillRequest{Name: "weekly-digest"})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("failing DeleteSkill code = %v, want internal", connect.CodeOf(err))
	}
}

type stubNodeTransfers struct {
	items   []client.NodeTransfer
	listErr error
}

func (s *stubNodeTransfers) ListTransfers(context.Context) ([]client.NodeTransfer, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return slices.Clone(s.items), nil
}

func (s *stubNodeTransfers) CancelTransfer(_ context.Context, id string) (client.NodeTransfer, error) {
	if strings.TrimSpace(id) == "" {
		return client.NodeTransfer{}, client.ErrInvalidTransferID
	}
	if id == "boom" {
		return client.NodeTransfer{}, errors.New("cancel boom")
	}
	for i := range s.items {
		if s.items[i].ID != id {
			continue
		}
		if s.items[i].State != "running" && s.items[i].State != "waiting" {
			return client.NodeTransfer{}, client.ErrTransferDone
		}
		s.items[i].State = "canceled"
		s.items[i].WaitingFor = ""
		s.items[i].Error = "canceled"
		s.items[i].FinishedAt = "2026-12-30T05:10:00Z"
		return s.items[i], nil
	}
	return client.NodeTransfer{}, client.ErrTransferNotFound
}

// Pipeline: ClientService ListNodeTransfers and CancelNodeTransfer delegate to NodeTransfers
func TestPipelineClientServiceListNodeTransfersAndCancelNodeTransferDelegateToNodeTransfers(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)

	// Unconfigured NodeTransfers returns CodeUnimplemented.
	if _, err := f.client.ListNodeTransfers(t.Context(), connect.NewRequest(&clientv1.ListNodeTransfersRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("nil transfers ListNodeTransfers code = %v, want unimplemented", connect.CodeOf(err))
	}
	if _, err := f.client.CancelNodeTransfer(t.Context(), connect.NewRequest(&clientv1.CancelNodeTransferRequest{Id: "tr-1"})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("nil transfers CancelNodeTransfer code = %v, want unimplemented", connect.CodeOf(err))
	}

	stub := &stubNodeTransfers{
		items: []client.NodeTransfer{
			{
				ID:               "tr-wait",
				SourceNode:       "phone",
				SourcePath:       "/sdcard/DCIM",
				DestNode:         "nest",
				DestPath:         "/srv/photos",
				IsDir:            true,
				FilesDone:        3,
				FilesTotal:       10,
				CurrentFile:      "4.jpg",
				State:            "waiting",
				WaitingFor:       "phone",
				BytesTransferred: 3145728,
				TotalBytes:       10485760,
				Via:              "relay",
				StartedAt:        "2026-12-30T05:00:00Z",
			},
			{
				ID:               "tr-run",
				SourceNode:       "laptop",
				SourcePath:       "/tmp/archive.tar",
				DestNode:         "pc",
				DestPath:         "/data/archive.tar",
				State:            "running",
				BytesTransferred: 5242880,
				TotalBytes:       10485760,
				Via:              "lan",
				RateBytesPerSec:  1048576,
				ETASeconds:       5,
				StartedAt:        "2026-12-30T05:01:00Z",
			},
			{
				ID:               "tr-done",
				SourceNode:       "nest",
				SourcePath:       "/srv/backup.zip",
				DestNode:         "laptop",
				DestPath:         "/tmp/backup.zip",
				State:            "completed",
				BytesTransferred: 2048,
				TotalBytes:       2048,
				Via:              "relay",
				StartedAt:        "2026-12-30T04:50:00Z",
				FinishedAt:       "2026-12-30T04:51:00Z",
			},
		},
	}

	p, h := client.Handler(
		f.mgr, f.mgr, f.engines, stubStatus{}, stubNodeActions{},
		func(_ context.Context, auth string) error {
			if auth != "tma ok" {
				return errors.New("unauthorized")
			}
			return nil
		},
		client.WithNodeTransfers(stub),
	)
	mux := http.NewServeMux()
	mux.Handle(p, h)
	tc := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")

	if _, err := tc.ListNodeTransfers(t.Context(), connect.NewRequest(&clientv1.ListNodeTransfersRequest{})); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("unauthenticated ListNodeTransfers code = %v, want unauthenticated", connect.CodeOf(err))
	}

	listReq := connect.NewRequest(&clientv1.ListNodeTransfersRequest{})
	listReq.Header().Set("Authorization", "tma ok")
	listed, err := tc.ListNodeTransfers(t.Context(), listReq)
	if err != nil || len(listed.Msg.GetTransfers()) != 3 {
		t.Fatalf("ListNodeTransfers = (%+v, %v), want 3 transfers", listed, err)
	}
	w := listed.Msg.GetTransfers()[0]
	if w.GetId() != "tr-wait" || w.GetSourceNode() != "phone" || w.GetDestNode() != "nest" || !w.GetIsDir() ||
		w.GetFilesDone() != 3 || w.GetFilesTotal() != 10 || w.GetCurrentFile() != "4.jpg" ||
		w.GetState() != "waiting" || w.GetWaitingFor() != "phone" || w.GetBytesTransferred() != 3145728 ||
		w.GetTotalBytes() != 10485760 || w.GetVia() != "relay" || w.GetStartedAt() != "2026-12-30T05:00:00Z" {
		t.Fatalf("waiting transfer = %+v", w)
	}
	r := listed.Msg.GetTransfers()[1]
	if r.GetRateBytesPerSec() != 1048576 || r.GetEtaSeconds() != 5 || r.GetVia() != "lan" {
		t.Fatalf("running transfer = %+v", r)
	}

	// Cancel active waiting transfer succeeds.
	cancelWait := connect.NewRequest(&clientv1.CancelNodeTransferRequest{Id: "tr-wait"})
	cancelWait.Header().Set("Authorization", "tma ok")
	canceled, err := tc.CancelNodeTransfer(t.Context(), cancelWait)
	if err != nil || canceled.Msg.GetTransfer().GetState() != "canceled" || canceled.Msg.GetTransfer().GetError() != "canceled" || canceled.Msg.GetTransfer().GetFinishedAt() == "" {
		t.Fatalf("CancelNodeTransfer(tr-wait) = (%+v, %v)", canceled, err)
	}

	// Error mappings: empty -> invalid_argument, unknown -> not_found, finished -> failed_precondition, internal -> internal.
	for _, tcErr := range []struct {
		id   string
		want connect.Code
	}{
		{"", connect.CodeInvalidArgument},
		{"tr-missing", connect.CodeNotFound},
		{"tr-done", connect.CodeFailedPrecondition},
		{"tr-wait", connect.CodeFailedPrecondition},
		{"boom", connect.CodeInternal},
	} {
		req := connect.NewRequest(&clientv1.CancelNodeTransferRequest{Id: tcErr.id})
		req.Header().Set("Authorization", "tma ok")
		if _, err := tc.CancelNodeTransfer(t.Context(), req); connect.CodeOf(err) != tcErr.want {
			t.Fatalf("CancelNodeTransfer(%q) code = %v, want %v", tcErr.id, connect.CodeOf(err), tcErr.want)
		}
	}

	stub.listErr = errors.New("list boom")
	listErrReq := connect.NewRequest(&clientv1.ListNodeTransfersRequest{})
	listErrReq.Header().Set("Authorization", "tma ok")
	if _, err := tc.ListNodeTransfers(t.Context(), listErrReq); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("ListNodeTransfers(err) code = %v, want internal", connect.CodeOf(err))
	}
}

type stubAccountCommands struct {
	failingCommands
	connects       []string
	addAccounts    []string
	removes        []string
	removeAccounts [][2]string
	actionErr      error
}

func (s *stubAccountCommands) Connect(_ context.Context, server string) (connectors.Outcome, error) {
	s.connects = append(s.connects, server)
	if s.actionErr != nil {
		return connectors.Outcome{}, s.actionErr
	}
	return connectors.Outcome{
		Connector: connectors.Connector{Name: server, Title: "Gmail", URL: "https://gmail.mcp.test"},
		State:     "connected",
	}, nil
}

func (s *stubAccountCommands) AddAccount(_ context.Context, connector string) (connectors.Outcome, error) {
	s.addAccounts = append(s.addAccounts, connector)
	if s.actionErr != nil {
		return connectors.Outcome{}, s.actionErr
	}
	return connectors.Outcome{
		Connector: connectors.Connector{Name: connector, Title: "Gmail", URL: "https://gmail.mcp.test"},
		State:     "connected",
		Asks:      "https://accounts.example.com/o/oauth2/auth",
		Text:      "Gmail asks for a sign-in.",
	}, nil
}

func (s *stubAccountCommands) Remove(_ context.Context, connector string) (connectors.Connector, error) {
	s.removes = append(s.removes, connector)
	if s.actionErr != nil {
		return connectors.Connector{}, s.actionErr
	}
	return connectors.Connector{Name: connector, Title: "Gmail", URL: "https://gmail.mcp.test"}, nil
}

func (s *stubAccountCommands) RemoveAccount(_ context.Context, connector, account string) (connectors.Connector, error) {
	s.removeAccounts = append(s.removeAccounts, [2]string{connector, account})
	if s.actionErr != nil {
		return connectors.Connector{}, s.actionErr
	}
	return connectors.Connector{Name: connector, Title: "Gmail", URL: "https://gmail.mcp.test"}, nil
}

// Pipeline: ClientService and Mini App list, add, and remove OAuth provider accounts
func TestPipelineClientServiceOAuthProviderAccounts(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)

	queries := stubQueries{
		list: []connectors.ConnectorStatus{
			{
				Connector: connectors.Connector{
					Name:  "gmail",
					Title: "Gmail",
					URL:   "https://gmail.mcp.test",
				},
				State:            "connected",
				Asks:             "https://accounts.example.com/o/oauth2/pending",
				Accounts:         []string{"owner@example.com", "duq@example.com"},
				DefaultAccount:   "owner@example.com",
				SupportsAccounts: true,
			},
			{
				Connector: connectors.Connector{
					Name:  "srv",
					Title: "Srv",
					URL:   "https://srv.test/mcp",
				},
				State: "connected",
			},
		},
	}
	cmds := &stubAccountCommands{}
	p, h := client.Handler(queries, cmds, f.engines, stubStatus{}, stubNodeActions{}, func(context.Context, string) error { return nil })
	mux := http.NewServeMux()
	mux.Handle(p, h)
	c := clientv1connect.NewClientServiceClient(roundTripClient(mux), "http://client.test")

	// 1. ListConnectors exposes accounts, default_account, and supports_accounts.
	listed, err := c.ListConnectors(t.Context(), connect.NewRequest(&clientv1.ListConnectorsRequest{}))
	if err != nil || len(listed.Msg.GetConnectors()) != 2 {
		t.Fatalf("ListConnectors = (%+v, %v), want 2 connectors", listed, err)
	}
	gm := listed.Msg.GetConnectors()[0]
	if !gm.GetSupportsAccounts() || gm.GetDefaultAccount() != "owner@example.com" ||
		!slices.Equal(gm.GetAccounts(), []string{"owner@example.com", "duq@example.com"}) ||
		gm.GetAsks() != "https://accounts.example.com/o/oauth2/pending" {
		t.Fatalf("gmail connector = %+v", gm)
	}
	plain := listed.Msg.GetConnectors()[1]
	if plain.GetSupportsAccounts() || plain.GetDefaultAccount() != "" || len(plain.GetAccounts()) != 0 {
		t.Fatalf("plain connector = %+v", plain)
	}

	// 2. Connect without add_account delegates to Connect; with add_account: true delegates to AddAccount.
	connRes, err := c.Connect(t.Context(), connect.NewRequest(&clientv1.ConnectRequest{Server: "gmail"}))
	if err != nil || connRes.Msg.GetOutcome().GetState() != "connected" || !slices.Equal(cmds.connects, []string{"gmail"}) || len(cmds.addAccounts) != 0 {
		t.Fatalf("Connect(add_account=false) = (%+v, %v), connects=%v addAccounts=%v", connRes, err, cmds.connects, cmds.addAccounts)
	}
	addRes, err := c.Connect(t.Context(), connect.NewRequest(&clientv1.ConnectRequest{Server: "gmail", AddAccount: true}))
	if err != nil || addRes.Msg.GetOutcome().GetAsks() != "https://accounts.example.com/o/oauth2/auth" ||
		!slices.Equal(cmds.addAccounts, []string{"gmail"}) || len(cmds.connects) != 1 {
		t.Fatalf("Connect(add_account=true) = (%+v, %v), connects=%v addAccounts=%v", addRes, err, cmds.connects, cmds.addAccounts)
	}

	// 3. RemoveConnector with trimmed non-empty account delegates to RemoveAccount; empty/blank delegates to Remove.
	remAcctRes, err := c.RemoveConnector(t.Context(), connect.NewRequest(&clientv1.RemoveConnectorRequest{
		Connector: "gmail",
		Account:   "  duq@example.com  ",
	}))
	if err != nil || remAcctRes.Msg.GetConnector().GetName() != "gmail" ||
		!slices.Equal(cmds.removeAccounts, [][2]string{{"gmail", "duq@example.com"}}) || len(cmds.removes) != 0 {
		t.Fatalf("RemoveConnector(account) = (%+v, %v), removeAccounts=%v removes=%v", remAcctRes, err, cmds.removeAccounts, cmds.removes)
	}
	if _, err := c.RemoveConnector(t.Context(), connect.NewRequest(&clientv1.RemoveConnectorRequest{Connector: "gmail", Account: "   "})); err != nil {
		t.Fatalf("RemoveConnector(blank account): %v", err)
	}
	if _, err := c.RemoveConnector(t.Context(), connect.NewRequest(&clientv1.RemoveConnectorRequest{Connector: "gmail"})); err != nil {
		t.Fatalf("RemoveConnector(empty account): %v", err)
	}
	if !slices.Equal(cmds.removes, []string{"gmail", "gmail"}) || len(cmds.removeAccounts) != 1 {
		t.Fatalf("removes=%v removeAccounts=%v", cmds.removes, cmds.removeAccounts)
	}

	// 4. Refusals and internal errors from AddAccount and RemoveAccount map cleanly.
	cmds.actionErr = connectors.ActionRefusalError{Text: "not an OAuth provider"}
	if _, err := c.Connect(t.Context(), connect.NewRequest(&clientv1.ConnectRequest{Server: "srv", AddAccount: true})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("AddAccount refusal code = %v, want failed_precondition", connect.CodeOf(err))
	}
	if _, err := c.RemoveConnector(t.Context(), connect.NewRequest(&clientv1.RemoveConnectorRequest{Connector: "srv", Account: "a@b.c"})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("RemoveAccount refusal code = %v, want failed_precondition", connect.CodeOf(err))
	}
	cmds.actionErr = errors.New("store failure")
	if _, err := c.Connect(t.Context(), connect.NewRequest(&clientv1.ConnectRequest{Server: "gmail", AddAccount: true})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("AddAccount internal error code = %v, want internal", connect.CodeOf(err))
	}
	if _, err := c.RemoveConnector(t.Context(), connect.NewRequest(&clientv1.RemoveConnectorRequest{Connector: "gmail", Account: "a@b.c"})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("RemoveAccount internal error code = %v, want internal", connect.CodeOf(err))
	}

	// 5. Legacy ConnectorCommands without ConnectorAccountCommands returns CodeUnimplemented for multi-account flags only.
	pLegacy, hLegacy := client.Handler(queries, failingCommands{}, f.engines, stubStatus{}, stubNodeActions{}, func(context.Context, string) error { return nil })
	muxLegacy := http.NewServeMux()
	muxLegacy.Handle(pLegacy, hLegacy)
	lc := clientv1connect.NewClientServiceClient(roundTripClient(muxLegacy), "http://client.test")
	if _, err := lc.Connect(t.Context(), connect.NewRequest(&clientv1.ConnectRequest{Server: "srv"})); err != nil {
		t.Fatalf("legacy Connect(add_account=false) failed: %v", err)
	}
	if _, err := lc.RemoveConnector(t.Context(), connect.NewRequest(&clientv1.RemoveConnectorRequest{Connector: "srv", Account: "   "})); err != nil {
		t.Fatalf("legacy RemoveConnector(blank account) failed: %v", err)
	}
	if _, err := lc.Connect(t.Context(), connect.NewRequest(&clientv1.ConnectRequest{Server: "gmail", AddAccount: true})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("legacy Connect(add_account=true) code = %v, want unimplemented", connect.CodeOf(err))
	}
	if _, err := lc.RemoveConnector(t.Context(), connect.NewRequest(&clientv1.RemoveConnectorRequest{Connector: "gmail", Account: "duq@example.com"})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("legacy RemoveConnector(account) code = %v, want unimplemented", connect.CodeOf(err))
	}
}
