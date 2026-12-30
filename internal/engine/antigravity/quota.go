package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

type usageOutput struct {
	Status  string `json:"status"`
	Command struct {
		Data struct {
			Groups []usageGroupJSON `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

type usageGroupJSON struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Buckets     []usageBucketJSON `json:"buckets"`
}

type usageBucketJSON struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Description       string  `json:"description"`
	Window            string  `json:"window"`
	RemainingFraction float64 `json:"remaining_fraction"`
	ResetTime         string  `json:"reset_time"`
}

// Quota runs "<runtime> usage --json" with the adapter's three-variable environment and returns the parsed quota groups.
func Quota(ctx context.Context, cfg adapter.Config) ([]adapter.QuotaGroup, error) {
	raw, err := command(ctx, cfg, "usage", "--json").Output()
	if err != nil {
		return nil, engine.Stopped(ctx, fmt.Errorf("antigravity usage: %w", err))
	}
	return parseUsageJSON(raw)
}

func parseUsageJSON(raw []byte) ([]adapter.QuotaGroup, error) {
	var parsed usageOutput
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("antigravity usage json: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(parsed.Status), "SUCCESS") {
		return nil, errors.New("antigravity usage did not succeed")
	}
	groups := make([]adapter.QuotaGroup, 0, len(parsed.Command.Data.Groups))
	for _, g := range parsed.Command.Data.Groups {
		buckets := make([]adapter.QuotaBucket, 0, len(g.Buckets))
		for _, b := range g.Buckets {
			buckets = append(buckets, adapter.QuotaBucket{
				ID:                strings.TrimSpace(b.ID),
				Name:              strings.TrimSpace(b.Name),
				Description:       strings.TrimSpace(b.Description),
				Window:            strings.TrimSpace(b.Window),
				RemainingFraction: clampFraction(b.RemainingFraction),
				ResetTime:         strings.TrimSpace(b.ResetTime),
			})
		}
		groups = append(groups, adapter.QuotaGroup{
			Name:        strings.TrimSpace(g.Name),
			Description: strings.TrimSpace(g.Description),
			Buckets:     buckets,
		})
	}
	return groups, nil
}

func clampFraction(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
