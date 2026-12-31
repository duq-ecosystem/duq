// Package client serves ClientService over ConnectRPC and checks every request's launch data.
package client

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"connectrpc.com/connect"

	"github.com/duq-ecosystem/duq/internal/connectors"
	clientv1 "github.com/duq-ecosystem/duq/internal/gen/duq/client/v1"
	"github.com/duq-ecosystem/duq/internal/gen/duq/client/v1/clientv1connect"
)

// ConnectorQueries are the read actions over MCP connectors.
type ConnectorQueries interface {
	List(ctx context.Context) ([]connectors.ConnectorStatus, error)
	Search(ctx context.Context, query string) ([]connectors.Offer, string, error)
}

// ConnectorCommands are the mutating actions over MCP connectors.
type ConnectorCommands interface {
	Connect(ctx context.Context, server string) (connectors.Outcome, error)
	Key(ctx context.Context, connector, key string) (connectors.Outcome, error)
	SetTools(ctx context.Context, connector string, tools []string, state string) (connectors.Connector, int, error)
	Refresh(ctx context.Context, connector string) (connectors.Outcome, error)
	Remove(ctx context.Context, connector string) (connectors.Connector, error)
}

// ConnectorAccountCommands are optional multi-account OAuth provider actions on ConnectorCommands.
type ConnectorAccountCommands interface {
	AddAccount(ctx context.Context, connector string) (connectors.Outcome, error)
	RemoveAccount(ctx context.Context, connector, account string) (connectors.Connector, error)
}

// EngineActions are the domain actions over the active engine.
type EngineActions interface {
	Current() (string, []string)
	Switch(ctx context.Context, requestID, engine string) error
}

// ModelTier names one model level and its configured model identifier.
type ModelTier struct {
	Level string
	Model string
}

// NodeStatus describes one paired or connected node and its voice capability.
type NodeStatus struct {
	ID          string
	Name        string
	Title       string
	Description string
	Connected   bool
	Voice       bool
	Version     string
	Upgradable  bool
}

// NestStatus describes the connection state of the server's nest daemon.
type NestStatus struct {
	Connected bool
	Version   string
}

// NodeInvite describes generated single-use install commands for a node.
type NodeInvite struct {
	ID                    string
	Name                  string
	Title                 string
	Description           string
	InstallCommand        string
	WindowsInstallCommand string
	AndroidInstallURL     string
	AndroidPairURL        string
	ExpiresAt             string
}

// NodeActions are the lifecycle actions over paired nodes.
type NodeActions interface {
	Invite(ctx context.Context, name, title, description string) (NodeInvite, error)
	Rename(ctx context.Context, name, title string, description *string) (NodeStatus, error)
	Upgrade(ctx context.Context, name, requestID string) (string, error)
	Remove(ctx context.Context, name string) error
}

// NodeTransfer describes one active or recent node file or directory transfer.
type NodeTransfer struct {
	ID               string
	SourceNode       string
	SourcePath       string
	DestNode         string
	DestPath         string
	IsDir            bool
	FilesDone        int32
	FilesTotal       int32
	CurrentFile      string
	State            string
	WaitingFor       string
	BytesTransferred int64
	TotalBytes       int64
	Via              string
	RateBytesPerSec  int64
	ETASeconds       int64
	Error            string
	StartedAt        string
	FinishedAt       string
}

// NodeTransfers lists and cancels background node file and directory transfers.
type NodeTransfers interface {
	ListTransfers(ctx context.Context) ([]NodeTransfer, error)
	CancelTransfer(ctx context.Context, id string) (NodeTransfer, error)
}

// SystemStatus holds a read-only snapshot of Duq's active configuration and channels.
type SystemStatus struct {
	Version      string
	Engine       string
	Engines      []string
	Models       []ModelTier
	Channels     []string
	VoiceEnabled bool
	VoiceHealthy bool
	Nodes        []NodeStatus
	Nest         NestStatus
}

// ErrMediaNotFound is returned when a requested turn or media attachment index does not exist.
var ErrMediaNotFound = errors.New("turn media not found")

// ErrInvalidTelemetryWindow is returned when a requested telemetry window is not one of the supported values.
var ErrInvalidTelemetryWindow = errors.New("invalid telemetry window")

// ErrInvalidTransferID is returned when a transfer cancellation omits the transfer identifier.
var ErrInvalidTransferID = errors.New("transfer id is required")

// ErrTransferNotFound is returned when a requested node transfer identifier does not exist.
var ErrTransferNotFound = errors.New("node transfer not found")

// ErrTransferDone is returned when canceling a node transfer that has already finished.
var ErrTransferDone = errors.New("node transfer already finished")

type authHeaderKey struct{}

// AuthHeader returns the verified Authorization header of the current ClientService request.
func AuthHeader(ctx context.Context) string {
	if v, ok := ctx.Value(authHeaderKey{}).(string); ok {
		return v
	}
	return ""
}

// MediaRef describes one media attachment stored in a journal turn without carrying raw bytes.
type MediaRef struct {
	Index     int32
	Name      string
	MimeType  string
	SizeBytes int64
	Role      string
}

// MediaBlob holds the binary payload and metadata of one turn attachment.
type MediaBlob struct {
	Name     string
	MimeType string
	Data     []byte
}

// MessageAttachment carries one inbound binary attachment from a client.
type MessageAttachment struct {
	Name     string
	MimeType string
	Data     []byte
}

// InboundMessage carries a client-submitted message with optional text and binary attachments.
type InboundMessage struct {
	ID          string
	Text        string
	Attachments []MessageAttachment
}

// ActivityItem is a concise summary of one recorded turn in Duq's journal.
type ActivityItem struct {
	Turn     int64
	At       string
	Kind     string
	Input    string
	Answer   string
	Outcome  string
	Error    string
	Channel  string
	Modality string
	Media    []MediaRef
}

// StatusReader reads Duq's system status and recent journal activity for clients.
type StatusReader interface {
	Status(ctx context.Context) (SystemStatus, error)
	Activity(ctx context.Context, limit int, conversationOnly bool) ([]ActivityItem, error)
	WatchActivity(ctx context.Context, limit int, conversationOnly bool, send func([]ActivityItem) error) error
	TurnMedia(ctx context.Context, turn int64, index int) (MediaBlob, error)
}

// Messenger delivers multimodal owner messages from an authenticated client into the conversation.
type Messenger interface {
	SendMessage(ctx context.Context, msg InboundMessage) error
}

// TurnTelemetry summarizes turn outcomes and latencies in a telemetry window.
type TurnTelemetry struct {
	Total         int64
	Answered      int64
	Silent        int64
	Failed        int64
	Compactions   int64
	AvgDurationMs int64
	P95DurationMs int64
	MaxDurationMs int64
}

// TokenTelemetry holds token totals in a telemetry window.
type TokenTelemetry struct {
	InputTokens           int64
	OutputTokens          int64
	CacheReadTokens       int64
	CacheCreationTokens   int64
	ReasoningTokens       int64
	UsageUnavailableCount int64
}

// EngineTelemetry holds call counts, tokens, errors, and average step latency for one engine and level.
type EngineTelemetry struct {
	Engine                string
	Level                 string
	Calls                 int64
	Errors                int64
	InputTokens           int64
	OutputTokens          int64
	CacheReadTokens       int64
	CacheCreationTokens   int64
	ReasoningTokens       int64
	UsageUnavailableCount int64
	AvgDurationMs         int64
}

// ToolTelemetry holds call counts, error counts, and execution latencies for one tool.
type ToolTelemetry struct {
	Name          string
	Calls         int64
	Errors        int64
	AvgDurationMs int64
	P95DurationMs int64
	MaxDurationMs int64
}

// TaskTelemetry holds call counts, token totals, unmeasured calls, and latency percentiles for one invocation task.
type TaskTelemetry struct {
	Task                  string
	Calls                 int64
	Errors                int64
	InputTokens           int64
	OutputTokens          int64
	CacheReadTokens       int64
	CacheCreationTokens   int64
	ReasoningTokens       int64
	UsageUnavailableCount int64
	AvgDurationMs         int64
	P95DurationMs         int64
	MaxDurationMs         int64
}

// TelemetryFailure holds one categorized failure recorded in the journal.
type TelemetryFailure struct {
	Turn     int64
	At       string
	Kind     string
	Category string
	Message  string
}

// TelemetrySpan holds one recorded OpenTelemetry span.
type TelemetrySpan struct {
	TraceID      string
	SpanID       string
	ParentSpanID string
	Name         string
	StartedAt    string
	DurationMs   int64
	Status       string
	Error        string
	Attributes   map[string]string
}

// TelemetrySnapshot holds the dual-horizon operational telemetry snapshot for a time window.
type TelemetrySnapshot struct {
	Window        string
	GeneratedAt   string
	UptimeSeconds int64
	Turns         TurnTelemetry
	Tokens        TokenTelemetry
	Tasks         []TaskTelemetry
	Engines       []EngineTelemetry
	Tools         []ToolTelemetry
	DroppedSpans  int64
	DroppedUsage  int64
	Failures      []TelemetryFailure
	Spans         []TelemetrySpan
}

// TelemetryReader reads operational telemetry snapshots for clients.
type TelemetryReader interface {
	Telemetry(ctx context.Context, window string) (TelemetrySnapshot, error)
}

// Option configures optional ClientService handlers.
type Option func(*service)

// WithMessenger wires the Messenger handler for ClientService.SendMessage.
func WithMessenger(m Messenger) Option {
	return func(s *service) { s.messenger = m }
}

// WithTelemetry wires the TelemetryReader handler for ClientService.GetTelemetry.
func WithTelemetry(t TelemetryReader) Option {
	return func(s *service) { s.telemetry = t }
}

// WithNodeTransfers wires the NodeTransfers handler for ClientService.ListNodeTransfers and CancelNodeTransfer.
func WithNodeTransfers(t NodeTransfers) Option {
	return func(s *service) { s.transfers = t }
}

// WithEngineQuota wires the EngineQuotaReader handler for ClientService.GetEngineQuota.
func WithEngineQuota(q EngineQuotaReader) Option {
	return func(s *service) { s.quota = q }
}

type authInterceptor struct {
	check func(ctx context.Context, authHeader string) error
}

func (a authInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		auth := req.Header().Get("Authorization")
		if err := a.check(ctx, auth); err != nil {
			return nil, connect.NewError(connect.CodeUnauthenticated, err)
		}
		return next(context.WithValue(ctx, authHeaderKey{}, auth), req)
	}
}

func (a authInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (a authInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		auth := conn.RequestHeader().Get("Authorization")
		if err := a.check(ctx, auth); err != nil {
			return connect.NewError(connect.CodeUnauthenticated, err)
		}
		return next(context.WithValue(ctx, authHeaderKey{}, auth), conn)
	}
}

// Handler returns the ConnectRPC path prefix and HTTP handler for ClientService, authenticating every call with check.
func Handler(q ConnectorQueries, c ConnectorCommands, e EngineActions, status StatusReader, n NodeActions, check func(ctx context.Context, authHeader string) error, opts ...Option) (string, http.Handler) {
	svc := &service{queries: q, commands: c, engines: e, status: status, nodes: n}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	return clientv1connect.NewClientServiceHandler(
		svc,
		connect.WithInterceptors(authInterceptor{check: check}),
		connect.WithReadMaxBytes(32<<20),
	)
}

type service struct {
	queries   ConnectorQueries
	commands  ConnectorCommands
	engines   EngineActions
	quota     EngineQuotaReader
	status    StatusReader
	nodes     NodeActions
	transfers NodeTransfers
	messenger Messenger
	telemetry TelemetryReader
	skills    SkillActions
}

func (s *service) ListConnectors(ctx context.Context, _ *connect.Request[clientv1.ListConnectorsRequest]) (*connect.Response[clientv1.ListConnectorsResponse], error) {
	list, err := s.queries.List(ctx)
	if err != nil {
		return nil, toError(err)
	}
	out := make([]*clientv1.Connector, 0, len(list))
	for _, item := range list {
		out = append(out, toProtoConnector(item))
	}
	return connect.NewResponse(&clientv1.ListConnectorsResponse{Connectors: out}), nil
}

func (s *service) SearchConnectors(ctx context.Context, req *connect.Request[clientv1.SearchConnectorsRequest]) (*connect.Response[clientv1.SearchConnectorsResponse], error) {
	offers, warning, err := s.queries.Search(ctx, req.Msg.GetQuery())
	if err != nil {
		return nil, toError(err)
	}
	out := make([]*clientv1.Offer, 0, len(offers))
	for _, o := range offers {
		out = append(out, &clientv1.Offer{
			Name:        o.Name,
			Title:       o.Title,
			Description: o.Description,
			Package:     o.Package,
			NeedsKey:    o.NeedsKey,
			Checked:     o.Checked,
		})
	}
	return connect.NewResponse(&clientv1.SearchConnectorsResponse{Offers: out, Warning: warning}), nil
}

func (s *service) Connect(ctx context.Context, req *connect.Request[clientv1.ConnectRequest]) (*connect.Response[clientv1.ConnectResponse], error) {
	var (
		outcome connectors.Outcome
		err     error
	)
	if req.Msg.GetAddAccount() {
		ac, ok := s.commands.(ConnectorAccountCommands)
		if !ok {
			return nil, connect.NewError(connect.CodeUnimplemented, errors.New("multi-account sign-in not supported"))
		}
		outcome, err = ac.AddAccount(ctx, req.Msg.GetServer())
	} else {
		outcome, err = s.commands.Connect(ctx, req.Msg.GetServer())
	}
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.ConnectResponse{Outcome: toProtoOutcome(outcome)}), nil
}

func (s *service) GiveKey(ctx context.Context, req *connect.Request[clientv1.GiveKeyRequest]) (*connect.Response[clientv1.GiveKeyResponse], error) {
	outcome, err := s.commands.Key(ctx, req.Msg.GetConnector(), req.Msg.GetKey())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.GiveKeyResponse{Outcome: toProtoOutcome(outcome)}), nil
}

func (s *service) SetTools(ctx context.Context, req *connect.Request[clientv1.SetToolsRequest]) (*connect.Response[clientv1.SetToolsResponse], error) {
	c, _, err := s.commands.SetTools(ctx, req.Msg.GetConnector(), req.Msg.GetTools(), req.Msg.GetState())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.SetToolsResponse{Connector: toProtoBaseConnector(c)}), nil
}

func (s *service) RefreshConnector(ctx context.Context, req *connect.Request[clientv1.RefreshConnectorRequest]) (*connect.Response[clientv1.RefreshConnectorResponse], error) {
	outcome, err := s.commands.Refresh(ctx, req.Msg.GetConnector())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.RefreshConnectorResponse{Outcome: toProtoOutcome(outcome)}), nil
}

func (s *service) RemoveConnector(ctx context.Context, req *connect.Request[clientv1.RemoveConnectorRequest]) (*connect.Response[clientv1.RemoveConnectorResponse], error) {
	var (
		c   connectors.Connector
		err error
	)
	if acct := strings.TrimSpace(req.Msg.GetAccount()); acct != "" {
		ac, ok := s.commands.(ConnectorAccountCommands)
		if !ok {
			return nil, connect.NewError(connect.CodeUnimplemented, errors.New("multi-account removal not supported"))
		}
		c, err = ac.RemoveAccount(ctx, req.Msg.GetConnector(), acct)
	} else {
		c, err = s.commands.Remove(ctx, req.Msg.GetConnector())
	}
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.RemoveConnectorResponse{Connector: toProtoBaseConnector(c)}), nil
}

func (s *service) GetEngine(_ context.Context, _ *connect.Request[clientv1.GetEngineRequest]) (*connect.Response[clientv1.GetEngineResponse], error) {
	current, names := s.engines.Current()
	return connect.NewResponse(&clientv1.GetEngineResponse{Current: current, Names: names}), nil
}

func (s *service) SwitchEngine(ctx context.Context, req *connect.Request[clientv1.SwitchEngineRequest]) (*connect.Response[clientv1.SwitchEngineResponse], error) {
	if err := s.engines.Switch(ctx, "client:"+req.Msg.GetName(), req.Msg.GetName()); err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.SwitchEngineResponse{}), nil
}

func (s *service) GetStatus(ctx context.Context, _ *connect.Request[clientv1.GetStatusRequest]) (*connect.Response[clientv1.GetStatusResponse], error) {
	if s.status == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("status reader not configured"))
	}
	st, err := s.status.Status(ctx)
	if err != nil {
		return nil, toError(err)
	}
	modelsOut := make([]*clientv1.ModelTier, 0, len(st.Models))
	for _, m := range st.Models {
		modelsOut = append(modelsOut, &clientv1.ModelTier{Level: m.Level, Model: m.Model})
	}
	nodesOut := make([]*clientv1.NodeStatus, 0, len(st.Nodes))
	for _, n := range st.Nodes {
		nodesOut = append(nodesOut, toProtoNode(n))
	}
	return connect.NewResponse(&clientv1.GetStatusResponse{
		Version:      st.Version,
		Engine:       st.Engine,
		Engines:      st.Engines,
		Models:       modelsOut,
		Channels:     st.Channels,
		VoiceEnabled: st.VoiceEnabled,
		VoiceHealthy: st.VoiceHealthy,
		Nodes:        nodesOut,
		Nest: &clientv1.NestStatus{
			Connected: st.Nest.Connected,
			Version:   st.Nest.Version,
		},
	}), nil
}

func (s *service) ListActivity(ctx context.Context, req *connect.Request[clientv1.ListActivityRequest]) (*connect.Response[clientv1.ListActivityResponse], error) {
	if s.status == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("status reader not configured"))
	}
	limit := clampActivityLimit(req.Msg.GetLimit())
	items, err := s.status.Activity(ctx, limit, req.Msg.GetConversationOnly())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.ListActivityResponse{Items: toProtoActivityItems(items)}), nil
}

func (s *service) WatchActivity(ctx context.Context, req *connect.Request[clientv1.WatchActivityRequest], stream *connect.ServerStream[clientv1.WatchActivityResponse]) error {
	if s.status == nil {
		return connect.NewError(connect.CodeUnimplemented, errors.New("status reader not configured"))
	}
	limit := clampActivityLimit(req.Msg.GetLimit())
	err := s.status.WatchActivity(ctx, limit, req.Msg.GetConversationOnly(), func(items []ActivityItem) error {
		return stream.Send(&clientv1.WatchActivityResponse{Items: toProtoActivityItems(items)})
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil //nolint:nilerr // client-canceled WatchActivity stream ends cleanly.
		}
		return toError(err)
	}
	return nil
}

func (s *service) GetTurnMedia(ctx context.Context, req *connect.Request[clientv1.GetTurnMediaRequest]) (*connect.Response[clientv1.GetTurnMediaResponse], error) {
	if s.status == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("status reader not configured"))
	}
	blob, err := s.status.TurnMedia(ctx, req.Msg.GetTurn(), int(req.Msg.GetIndex()))
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.GetTurnMediaResponse{
		Name:     blob.Name,
		MimeType: blob.MimeType,
		Data:     blob.Data,
	}), nil
}

func (s *service) SendMessage(ctx context.Context, req *connect.Request[clientv1.SendMessageRequest]) (*connect.Response[clientv1.SendMessageResponse], error) {
	if s.messenger == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("messenger not configured"))
	}
	atts := make([]MessageAttachment, 0, len(req.Msg.GetAttachments()))
	for _, a := range req.Msg.GetAttachments() {
		atts = append(atts, MessageAttachment{
			Name:     a.GetName(),
			MimeType: a.GetMimeType(),
			Data:     a.GetData(),
		})
	}
	if err := s.messenger.SendMessage(ctx, InboundMessage{
		ID:          req.Msg.GetId(),
		Text:        req.Msg.GetText(),
		Attachments: atts,
	}); err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.SendMessageResponse{}), nil
}

func (s *service) GetTelemetry(ctx context.Context, req *connect.Request[clientv1.GetTelemetryRequest]) (*connect.Response[clientv1.GetTelemetryResponse], error) {
	if s.telemetry == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("telemetry reader not configured"))
	}
	snap, err := s.telemetry.Telemetry(ctx, req.Msg.GetWindow())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(toProtoTelemetry(snap)), nil
}

func toProtoTelemetry(snap TelemetrySnapshot) *clientv1.GetTelemetryResponse {
	return &clientv1.GetTelemetryResponse{
		Window:        snap.Window,
		GeneratedAt:   snap.GeneratedAt,
		UptimeSeconds: snap.UptimeSeconds,
		Turns: &clientv1.TurnTelemetry{
			Total:         snap.Turns.Total,
			Answered:      snap.Turns.Answered,
			Silent:        snap.Turns.Silent,
			Failed:        snap.Turns.Failed,
			Compactions:   snap.Turns.Compactions,
			AvgDurationMs: snap.Turns.AvgDurationMs,
			P95DurationMs: snap.Turns.P95DurationMs,
			MaxDurationMs: snap.Turns.MaxDurationMs,
		},
		Tokens: &clientv1.TokenTelemetry{
			InputTokens:           snap.Tokens.InputTokens,
			OutputTokens:          snap.Tokens.OutputTokens,
			CacheReadTokens:       snap.Tokens.CacheReadTokens,
			CacheCreationTokens:   snap.Tokens.CacheCreationTokens,
			ReasoningTokens:       snap.Tokens.ReasoningTokens,
			UsageUnavailableCount: snap.Tokens.UsageUnavailableCount,
		},
		Tasks:        toProtoTasks(snap.Tasks),
		Engines:      toProtoEngines(snap.Engines),
		Tools:        toProtoTools(snap.Tools),
		DroppedSpans: snap.DroppedSpans,
		DroppedUsage: snap.DroppedUsage,
		Failures:     toProtoFailures(snap.Failures),
		Spans:        toProtoSpans(snap.Spans),
	}
}

func toProtoTasks(in []TaskTelemetry) []*clientv1.TaskTelemetry {
	out := make([]*clientv1.TaskTelemetry, 0, len(in))
	for _, tk := range in {
		out = append(out, &clientv1.TaskTelemetry{
			Task:                  tk.Task,
			Calls:                 tk.Calls,
			Errors:                tk.Errors,
			InputTokens:           tk.InputTokens,
			OutputTokens:          tk.OutputTokens,
			CacheReadTokens:       tk.CacheReadTokens,
			CacheCreationTokens:   tk.CacheCreationTokens,
			ReasoningTokens:       tk.ReasoningTokens,
			UsageUnavailableCount: tk.UsageUnavailableCount,
			AvgDurationMs:         tk.AvgDurationMs,
			P95DurationMs:         tk.P95DurationMs,
			MaxDurationMs:         tk.MaxDurationMs,
		})
	}
	return out
}

func toProtoEngines(in []EngineTelemetry) []*clientv1.EngineTelemetry {
	out := make([]*clientv1.EngineTelemetry, 0, len(in))
	for _, e := range in {
		out = append(out, &clientv1.EngineTelemetry{
			Engine:                e.Engine,
			Level:                 e.Level,
			Calls:                 e.Calls,
			Errors:                e.Errors,
			InputTokens:           e.InputTokens,
			OutputTokens:          e.OutputTokens,
			CacheReadTokens:       e.CacheReadTokens,
			CacheCreationTokens:   e.CacheCreationTokens,
			ReasoningTokens:       e.ReasoningTokens,
			UsageUnavailableCount: e.UsageUnavailableCount,
			AvgDurationMs:         e.AvgDurationMs,
		})
	}
	return out
}

func toProtoTools(in []ToolTelemetry) []*clientv1.ToolTelemetry {
	out := make([]*clientv1.ToolTelemetry, 0, len(in))
	for _, t := range in {
		out = append(out, &clientv1.ToolTelemetry{
			Name:          t.Name,
			Calls:         t.Calls,
			Errors:        t.Errors,
			AvgDurationMs: t.AvgDurationMs,
			P95DurationMs: t.P95DurationMs,
			MaxDurationMs: t.MaxDurationMs,
		})
	}
	return out
}

func toProtoFailures(in []TelemetryFailure) []*clientv1.TelemetryFailure {
	out := make([]*clientv1.TelemetryFailure, 0, len(in))
	for _, f := range in {
		out = append(out, &clientv1.TelemetryFailure{
			Turn:     f.Turn,
			At:       f.At,
			Kind:     f.Kind,
			Category: f.Category,
			Message:  f.Message,
		})
	}
	return out
}

func toProtoSpans(in []TelemetrySpan) []*clientv1.TelemetrySpan {
	out := make([]*clientv1.TelemetrySpan, 0, len(in))
	for _, sp := range in {
		out = append(out, &clientv1.TelemetrySpan{
			TraceId:      sp.TraceID,
			SpanId:       sp.SpanID,
			ParentSpanId: sp.ParentSpanID,
			Name:         sp.Name,
			StartedAt:    sp.StartedAt,
			DurationMs:   sp.DurationMs,
			Status:       sp.Status,
			Error:        sp.Error,
			Attributes:   sp.Attributes,
		})
	}
	return out
}

func clampActivityLimit(raw int32) int {
	limit := int(raw)
	if limit <= 0 || limit > 50 {
		return 20
	}
	return limit
}

func toProtoActivityItems(items []ActivityItem) []*clientv1.ActivityItem {
	out := make([]*clientv1.ActivityItem, 0, len(items))
	for _, item := range items {
		media := make([]*clientv1.MediaRef, 0, len(item.Media))
		for _, m := range item.Media {
			media = append(media, &clientv1.MediaRef{
				Index:     m.Index,
				Name:      m.Name,
				MimeType:  m.MimeType,
				SizeBytes: m.SizeBytes,
				Role:      m.Role,
			})
		}
		out = append(out, &clientv1.ActivityItem{
			Turn:     item.Turn,
			At:       item.At,
			Kind:     item.Kind,
			Input:    item.Input,
			Answer:   item.Answer,
			Outcome:  item.Outcome,
			Error:    item.Error,
			Channel:  item.Channel,
			Modality: item.Modality,
			Media:    media,
		})
	}
	return out
}

func (s *service) CreateNodeInvite(ctx context.Context, req *connect.Request[clientv1.CreateNodeInviteRequest]) (*connect.Response[clientv1.CreateNodeInviteResponse], error) {
	if s.nodes == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("node actions not configured"))
	}
	inv, err := s.nodes.Invite(ctx, req.Msg.GetName(), req.Msg.GetTitle(), req.Msg.GetDescription())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.CreateNodeInviteResponse{
		Id:                    inv.ID,
		Name:                  inv.Name,
		Title:                 inv.Title,
		Description:           inv.Description,
		InstallCommand:        inv.InstallCommand,
		WindowsInstallCommand: inv.WindowsInstallCommand,
		AndroidInstallUrl:     inv.AndroidInstallURL,
		AndroidPairUrl:        inv.AndroidPairURL,
		ExpiresAt:             inv.ExpiresAt,
	}), nil
}

func (s *service) RenameNode(ctx context.Context, req *connect.Request[clientv1.RenameNodeRequest]) (*connect.Response[clientv1.RenameNodeResponse], error) {
	if s.nodes == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("node actions not configured"))
	}
	st, err := s.nodes.Rename(ctx, req.Msg.GetName(), req.Msg.GetTitle(), req.Msg.Description)
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.RenameNodeResponse{Node: toProtoNode(st)}), nil
}

func (s *service) UpgradeNode(ctx context.Context, req *connect.Request[clientv1.UpgradeNodeRequest]) (*connect.Response[clientv1.UpgradeNodeResponse], error) {
	if s.nodes == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("node actions not configured"))
	}
	ver, err := s.nodes.Upgrade(ctx, req.Msg.GetName(), "client:"+req.Msg.GetName())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.UpgradeNodeResponse{Version: ver}), nil
}

func (s *service) RemoveNode(ctx context.Context, req *connect.Request[clientv1.RemoveNodeRequest]) (*connect.Response[clientv1.RemoveNodeResponse], error) {
	if s.nodes == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("node actions not configured"))
	}
	if err := s.nodes.Remove(ctx, req.Msg.GetName()); err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.RemoveNodeResponse{}), nil
}

func (s *service) ListNodeTransfers(ctx context.Context, _ *connect.Request[clientv1.ListNodeTransfersRequest]) (*connect.Response[clientv1.ListNodeTransfersResponse], error) {
	if s.transfers == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("node transfers not configured"))
	}
	list, err := s.transfers.ListTransfers(ctx)
	if err != nil {
		return nil, toError(err)
	}
	out := make([]*clientv1.NodeTransfer, 0, len(list))
	for _, tr := range list {
		out = append(out, toProtoNodeTransfer(tr))
	}
	return connect.NewResponse(&clientv1.ListNodeTransfersResponse{Transfers: out}), nil
}

func (s *service) CancelNodeTransfer(ctx context.Context, req *connect.Request[clientv1.CancelNodeTransferRequest]) (*connect.Response[clientv1.CancelNodeTransferResponse], error) {
	if s.transfers == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("node transfers not configured"))
	}
	tr, err := s.transfers.CancelTransfer(ctx, req.Msg.GetId())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.CancelNodeTransferResponse{Transfer: toProtoNodeTransfer(tr)}), nil
}

func toProtoNodeTransfer(tr NodeTransfer) *clientv1.NodeTransfer {
	return &clientv1.NodeTransfer{
		Id:               tr.ID,
		SourceNode:       tr.SourceNode,
		SourcePath:       tr.SourcePath,
		DestNode:         tr.DestNode,
		DestPath:         tr.DestPath,
		IsDir:            tr.IsDir,
		FilesDone:        tr.FilesDone,
		FilesTotal:       tr.FilesTotal,
		CurrentFile:      tr.CurrentFile,
		State:            tr.State,
		WaitingFor:       tr.WaitingFor,
		BytesTransferred: tr.BytesTransferred,
		TotalBytes:       tr.TotalBytes,
		Via:              tr.Via,
		RateBytesPerSec:  tr.RateBytesPerSec,
		EtaSeconds:       tr.ETASeconds,
		Error:            tr.Error,
		StartedAt:        tr.StartedAt,
		FinishedAt:       tr.FinishedAt,
	}
}

func toProtoNode(n NodeStatus) *clientv1.NodeStatus {
	return &clientv1.NodeStatus{
		Id:          n.ID,
		Name:        n.Name,
		Title:       n.Title,
		Description: n.Description,
		Connected:   n.Connected,
		Voice:       n.Voice,
		Version:     n.Version,
		Upgradable:  n.Upgradable,
	}
}

func toError(err error) error {
	var refusal connectors.ActionRefusalError
	if errors.As(err, &refusal) || errors.Is(err, ErrTransferDone) {
		return connect.NewError(connect.CodeFailedPrecondition, err)
	}
	if errors.Is(err, ErrMediaNotFound) || errors.Is(err, ErrSkillNotFound) || errors.Is(err, ErrTransferNotFound) {
		return connect.NewError(connect.CodeNotFound, err)
	}
	if errors.Is(err, ErrInvalidTelemetryWindow) || errors.Is(err, ErrInvalidSkill) || errors.Is(err, ErrInvalidTransferID) {
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	return connect.NewError(connect.CodeInternal, err)
}

func placeOf(c connectors.Connector) string {
	if c.Package != nil {
		return c.Package.Identifier
	}
	return c.URL
}

func toProtoBaseConnector(c connectors.Connector) *clientv1.Connector {
	return &clientv1.Connector{
		Name:        c.Name,
		Title:       c.Title,
		Place:       placeOf(c),
		Description: c.Description,
	}
}

func toProtoConnector(s connectors.ConnectorStatus) *clientv1.Connector {
	toolsOut := make([]*clientv1.Tool, 0, len(s.Tools))
	for _, t := range s.Tools {
		toolsOut = append(toolsOut, &clientv1.Tool{Name: t.Name, State: string(t.State)})
	}
	leftOut := make([]*clientv1.LeftTool, 0, len(s.Left))
	for _, l := range s.Left {
		leftOut = append(leftOut, &clientv1.LeftTool{Name: l.Name, Why: l.Why})
	}
	return &clientv1.Connector{
		Name:             s.Connector.Name,
		Title:            s.Connector.Title,
		Description:      s.Connector.Description,
		Place:            placeOf(s.Connector),
		State:            s.State,
		Asks:             s.Asks,
		Error:            s.Error,
		Tools:            toolsOut,
		Left:             leftOut,
		Accounts:         s.Accounts,
		DefaultAccount:   s.DefaultAccount,
		SupportsAccounts: s.SupportsAccounts,
	}
}

func toProtoOutcome(o connectors.Outcome) *clientv1.Outcome {
	return &clientv1.Outcome{
		Connector: toProtoBaseConnector(o.Connector),
		State:     o.State,
		Asks:      o.Asks,
		Text:      o.Text,
	}
}
