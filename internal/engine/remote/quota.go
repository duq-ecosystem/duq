package remote

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/engine"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
)

// QuotaBucket is one rolling subscription quota window carried over EngineService.GetQuota.
type QuotaBucket struct {
	ID                string
	Name              string
	Description       string
	Window            string
	RemainingFraction float64
	ResetTime         string
}

// QuotaGroup is one model family sharing subscription quota windows over EngineService.GetQuota.
type QuotaGroup struct {
	Name        string
	Description string
	Buckets     []QuotaBucket
}

// GetQuota returns the served engine's subscription quota snapshot when WithQuota was configured.
func (s *Server) GetQuota(ctx context.Context, _ *enginev2.GetQuotaRequest) (*enginev2.GetQuotaResponse, error) {
	if s.quota == nil {
		return &enginev2.GetQuotaResponse{Supported: false}, nil
	}
	groups, err := s.quota(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &enginev2.GetQuotaResponse{
		Supported: true,
		Groups:    toProtoQuotaGroups(groups),
	}, nil
}

// Quota fetches the served engine's subscription quota snapshot over EngineService.GetQuota.
func (c *Client) Quota(ctx context.Context) ([]QuotaGroup, bool, error) {
	resp, err := c.service.GetQuota(ctx, &enginev2.GetQuotaRequest{})
	if err != nil {
		return nil, false, engine.Stopped(ctx, reached(err))
	}
	if !resp.GetSupported() {
		return nil, false, nil
	}
	return fromProtoQuotaGroups(resp.GetGroups()), true, nil
}

func toProtoQuotaGroups(in []QuotaGroup) []*enginev2.QuotaGroup {
	out := make([]*enginev2.QuotaGroup, 0, len(in))
	for _, g := range in {
		buckets := make([]*enginev2.QuotaBucket, 0, len(g.Buckets))
		for _, b := range g.Buckets {
			buckets = append(buckets, &enginev2.QuotaBucket{
				Id:                b.ID,
				Name:              b.Name,
				Description:       b.Description,
				Window:            b.Window,
				RemainingFraction: b.RemainingFraction,
				ResetTime:         b.ResetTime,
			})
		}
		out = append(out, &enginev2.QuotaGroup{
			Name:        g.Name,
			Description: g.Description,
			Buckets:     buckets,
		})
	}
	return out
}

func fromProtoQuotaGroups(in []*enginev2.QuotaGroup) []QuotaGroup {
	out := make([]QuotaGroup, 0, len(in))
	for _, g := range in {
		buckets := make([]QuotaBucket, 0, len(g.GetBuckets()))
		for _, b := range g.GetBuckets() {
			buckets = append(buckets, QuotaBucket{
				ID:                b.GetId(),
				Name:              b.GetName(),
				Description:       b.GetDescription(),
				Window:            b.GetWindow(),
				RemainingFraction: b.GetRemainingFraction(),
				ResetTime:         b.GetResetTime(),
			})
		}
		out = append(out, QuotaGroup{
			Name:        g.GetName(),
			Description: g.GetDescription(),
			Buckets:     buckets,
		})
	}
	return out
}
