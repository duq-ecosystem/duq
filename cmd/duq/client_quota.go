package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/engine"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

const (
	engineQuotaCacheTTL = 15 * time.Second
	engineQuotaTimeout  = 10 * time.Second
)

type quotaFetcher func(ctx context.Context) ([]client.QuotaGroup, bool, error)

type remoteQuotaClient interface {
	Quota(ctx context.Context) ([]remote.QuotaGroup, bool, error)
}

func (p program) readCoreQuotaConfig(named namedEngine, log *slog.Logger) (engineadapter.Config, error) {
	if named.adapter.Runtime || named.adapter.Quota == nil {
		return engineadapter.Config{}, nil
	}
	return p.engineConfig(named, log)
}

func engineQuotaOptions(e namedEngine, engineCfg engineadapter.Config) []remote.ServerOption {
	if e.adapter.Quota == nil {
		return nil
	}
	cfgQuota := engineCfg
	cfgQuota.Credentials = credentials(e.adapter, e.name, engineCfg.Place.Dir, nil)
	return []remote.ServerOption{remote.WithQuota(func(ctx context.Context) ([]remote.QuotaGroup, error) {
		groups, err := e.adapter.Quota(ctx, cfgQuota)
		if err != nil {
			return nil, err
		}
		return adapterToRemoteQuota(groups), nil
	})}
}

func buildCoreQuotaFetcher(e namedEngine, cfg engineadapter.Config, defaultEng engine.Engine, store secrets.Store) quotaFetcher {
	if rc, ok := defaultEng.(remoteQuotaClient); ok {
		return func(ctx context.Context) ([]client.QuotaGroup, bool, error) {
			groups, supported, err := rc.Quota(ctx)
			if err != nil || !supported {
				return nil, supported, err
			}
			return remoteToClientQuota(groups), true, nil
		}
	}
	if e.adapter.Quota == nil {
		return func(context.Context) ([]client.QuotaGroup, bool, error) {
			return nil, false, nil
		}
	}
	cfgLocal := cfg
	cfgLocal.Credentials = credentials(e.adapter, e.name, cfgLocal.Place.Dir, store)
	return func(ctx context.Context) ([]client.QuotaGroup, bool, error) {
		groups, err := e.adapter.Quota(ctx, cfgLocal)
		if err != nil {
			return nil, false, err
		}
		return adapterToClientQuota(groups), true, nil
	}
}

type clientEngineQuota struct {
	engines *enginecommand.Engines
	fetch   quotaFetcher
	now     func() time.Time
	ttl     time.Duration

	mu       sync.Mutex
	cached   client.EngineQuota
	cachedAt time.Time
}

func newClientEngineQuota(engines *enginecommand.Engines, fetch quotaFetcher) *clientEngineQuota {
	return &clientEngineQuota{
		engines: engines,
		fetch:   fetch,
		now:     time.Now,
		ttl:     engineQuotaCacheTTL,
	}
}

func (q *clientEngineQuota) Quota(ctx context.Context, refresh bool) (client.EngineQuota, error) {
	var current string
	if q.engines != nil {
		current, _ = q.engines.Current()
	}
	if q.fetch == nil {
		return client.EngineQuota{Engine: current, Supported: false}, nil
	}
	now := q.now()
	if !refresh {
		q.mu.Lock()
		if !q.cachedAt.IsZero() && q.cached.Engine == current && now.Sub(q.cachedAt) < q.ttl {
			snap := q.cached
			q.mu.Unlock()
			return snap, nil
		}
		q.mu.Unlock()
	}

	callCtx, cancel := context.WithTimeout(ctx, engineQuotaTimeout)
	defer cancel()
	groups, supported, err := q.fetch(callCtx)
	if err != nil {
		return client.EngineQuota{}, err
	}
	snap := client.EngineQuota{
		Engine:    current,
		Supported: supported,
		Groups:    groups,
	}
	q.mu.Lock()
	q.cached = snap
	q.cachedAt = q.now()
	q.mu.Unlock()
	return snap, nil
}

func mapSlice[A, B any](in []A, fn func(A) B) []B {
	out := make([]B, 0, len(in))
	for _, v := range in {
		out = append(out, fn(v))
	}
	return out
}

func adapterToRemoteQuota(in []engineadapter.QuotaGroup) []remote.QuotaGroup {
	return mapSlice(in, func(g engineadapter.QuotaGroup) remote.QuotaGroup {
		return remote.QuotaGroup{
			Name:        g.Name,
			Description: g.Description,
			Buckets: mapSlice(g.Buckets, func(b engineadapter.QuotaBucket) remote.QuotaBucket {
				return remote.QuotaBucket(b)
			}),
		}
	})
}

func adapterToClientQuota(in []engineadapter.QuotaGroup) []client.QuotaGroup {
	return mapSlice(in, func(g engineadapter.QuotaGroup) client.QuotaGroup {
		return client.QuotaGroup{
			Name:        g.Name,
			Description: g.Description,
			Buckets: mapSlice(g.Buckets, func(b engineadapter.QuotaBucket) client.QuotaBucket {
				return client.QuotaBucket(b)
			}),
		}
	})
}

func remoteToClientQuota(in []remote.QuotaGroup) []client.QuotaGroup {
	return mapSlice(in, func(g remote.QuotaGroup) client.QuotaGroup {
		return client.QuotaGroup{
			Name:        g.Name,
			Description: g.Description,
			Buckets: mapSlice(g.Buckets, func(b remote.QuotaBucket) client.QuotaBucket {
				return client.QuotaBucket(b)
			}),
		}
	})
}
