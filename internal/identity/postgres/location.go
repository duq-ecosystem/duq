package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/duq-ecosystem/duq/internal/identity"
)

var _ identity.Locations = (*Identity)(nil)

// GetLocation returns the stored geographic fix of userID and whether one is set.
func (i *Identity) GetLocation(ctx context.Context, userID string) (identity.Location, bool, error) {
	id := strings.TrimSpace(userID)
	if id == "" {
		return identity.Location{}, false, nil
	}
	var lat, lon *float64
	var acc float64
	var place, tz, source string
	var updatedAt *time.Time
	err := i.pool.QueryRow(ctx, `SELECT location_lat, location_lon, location_accuracy_m, location_place, location_timezone, location_source, location_updated_at
		FROM users WHERE id = $1::uuid`, id).Scan(&lat, &lon, &acc, &place, &tz, &source, &updatedAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return identity.Location{}, false, nil
	case err != nil:
		return identity.Location{}, false, err
	case lat == nil || lon == nil:
		return identity.Location{}, false, nil
	}
	var ts time.Time
	if updatedAt != nil {
		ts = updatedAt.UTC()
	}
	return identity.Location{
		Latitude:       *lat,
		Longitude:      *lon,
		AccuracyMeters: acc,
		Place:          place,
		Timezone:       tz,
		Source:         source,
		UpdatedAt:      ts,
	}, true, nil
}

// SetLocation validates and stores loc on userID's row in users.
func (i *Identity) SetLocation(ctx context.Context, userID string, loc identity.Location) error {
	norm, err := identity.NormalizeLocation(loc, time.Now().UTC())
	if err != nil {
		return err
	}
	id := strings.TrimSpace(userID)
	if id == "" {
		return identity.ErrInvalidLocation
	}
	_, err = i.pool.Exec(ctx, `UPDATE users SET
		location_lat = $2,
		location_lon = $3,
		location_accuracy_m = $4,
		location_place = $5,
		location_timezone = $6,
		location_source = $7,
		location_updated_at = $8
		WHERE id = $1::uuid`,
		id, norm.Latitude, norm.Longitude, norm.AccuracyMeters, norm.Place, norm.Timezone, norm.Source, norm.UpdatedAt)
	return err
}

// ClearLocation removes any stored geographic fix of userID.
func (i *Identity) ClearLocation(ctx context.Context, userID string) error {
	id := strings.TrimSpace(userID)
	if id == "" {
		return nil
	}
	_, err := i.pool.Exec(ctx, `UPDATE users SET
		location_lat = NULL,
		location_lon = NULL,
		location_accuracy_m = 0,
		location_place = '',
		location_timezone = '',
		location_source = '',
		location_updated_at = NULL
		WHERE id = $1::uuid`, id)
	return err
}
