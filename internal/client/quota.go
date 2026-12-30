package client

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	clientv1 "github.com/duq-ecosystem/duq/internal/gen/duq/client/v1"
)

// QuotaBucket describes one rolling subscription quota window for an engine model group.
type QuotaBucket struct {
	ID                string
	Name              string
	Description       string
	Window            string
	RemainingFraction float64
	ResetTime         string
}

// QuotaGroup describes one model family sharing subscription quota windows.
type QuotaGroup struct {
	Name        string
	Description string
	Buckets     []QuotaBucket
}

// EngineQuota holds the active engine's subscription quota snapshot.
type EngineQuota struct {
	Engine    string
	Supported bool
	Groups    []QuotaGroup
}

// EngineQuotaReader reads remaining subscription quota limits for the active engine.
type EngineQuotaReader interface {
	Quota(ctx context.Context, refresh bool) (EngineQuota, error)
}

func (s *service) GetEngineQuota(ctx context.Context, req *connect.Request[clientv1.GetEngineQuotaRequest]) (*connect.Response[clientv1.GetEngineQuotaResponse], error) {
	if s.quota == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("engine quota reader not configured"))
	}
	snap, err := s.quota.Quota(ctx, req.Msg.GetRefresh())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.GetEngineQuotaResponse{
		Engine:    snap.Engine,
		Supported: snap.Supported,
		Groups:    toProtoQuotaGroups(snap.Groups),
	}), nil
}

func toProtoQuotaGroups(in []QuotaGroup) []*clientv1.QuotaGroup {
	out := make([]*clientv1.QuotaGroup, 0, len(in))
	for _, g := range in {
		buckets := make([]*clientv1.QuotaBucket, 0, len(g.Buckets))
		for _, b := range g.Buckets {
			buckets = append(buckets, &clientv1.QuotaBucket{
				Id:                b.ID,
				Name:              b.Name,
				Description:       b.Description,
				Window:            b.Window,
				RemainingFraction: b.RemainingFraction,
				ResetTime:         b.ResetTime,
			})
		}
		out = append(out, &clientv1.QuotaGroup{
			Name:        g.Name,
			Description: g.Description,
			Buckets:     buckets,
		})
	}
	return out
}
