// Package client serves ClientService over ConnectRPC and checks every request's launch data.
package client

import (
	"context"
	"errors"
	"net/http"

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

// Option configures optional ClientService handlers.
type Option func(*service)

// WithMessenger wires the Messenger handler for ClientService.SendMessage.
func WithMessenger(m Messenger) Option {
	return func(s *service) { s.messenger = m }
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
	status    StatusReader
	nodes     NodeActions
	messenger Messenger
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
	outcome, err := s.commands.Connect(ctx, req.Msg.GetServer())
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
	c, err := s.commands.Remove(ctx, req.Msg.GetConnector())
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
	if errors.As(err, &refusal) {
		return connect.NewError(connect.CodeFailedPrecondition, err)
	}
	if errors.Is(err, ErrMediaNotFound) {
		return connect.NewError(connect.CodeNotFound, err)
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
		Name:        s.Connector.Name,
		Title:       s.Connector.Title,
		Description: s.Connector.Description,
		Place:       placeOf(s.Connector),
		State:       s.State,
		Asks:        s.Asks,
		Error:       s.Error,
		Tools:       toolsOut,
		Left:        leftOut,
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
