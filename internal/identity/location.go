package identity

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	_ "time/tzdata" // Embed fallback IANA timezone database for ValidateLocation in minimal container images.
)

// ErrInvalidLocation reports out-of-range coordinates, negative accuracy, or an unrecognized IANA timezone.
var ErrInvalidLocation = errors.New("identity: invalid location")

// earthRadiusMeters is the mean spherical Earth radius used for distance comparisons between geographic fixes.
const earthRadiusMeters = 6371000.0

// Location is a user's stored geographic fix, human-readable place name, and IANA timezone.
type Location struct {
	Latitude       float64
	Longitude      float64
	AccuracyMeters float64
	Place          string
	Timezone       string
	Source         string
	UpdatedAt      time.Time
}

// Locations keeps users' stored geographic fixes (at most five methods per A-4).
type Locations interface {
	// GetLocation returns the stored location of userID and whether one is set.
	GetLocation(ctx context.Context, userID string) (Location, bool, error)
	// SetLocation stores loc for userID, refusing invalid coordinates or timezones with ErrInvalidLocation.
	SetLocation(ctx context.Context, userID string, loc Location) error
	// ClearLocation removes any stored location of userID; clearing an unset location succeeds.
	ClearLocation(ctx context.Context, userID string) error
}

// Geocoder resolves coordinates to a human-readable place and IANA timezone, or a place query to coordinates and timezone.
type Geocoder interface {
	// Reverse resolves (lat, lon) into a human-readable place name and IANA timezone.
	Reverse(ctx context.Context, lat, lon float64) (place, timezone string, err error)
	// Forward resolves a human-readable city or address query into coordinates, canonical place name, and IANA timezone.
	Forward(ctx context.Context, query string) (Location, error)
}

func inRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

func nonNegativeFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

// ValidateLocation checks that loc carries finite Earth coordinates, non-negative accuracy, and a valid optional IANA timezone.
func ValidateLocation(loc Location) error {
	if !inRange(loc.Latitude, -90, 90) || !inRange(loc.Longitude, -180, 180) || !nonNegativeFinite(loc.AccuracyMeters) {
		return ErrInvalidLocation
	}
	if tz := strings.TrimSpace(loc.Timezone); tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			return ErrInvalidLocation
		}
	}
	return nil
}

// NormalizeLocation validates and trims loc, defaulting UpdatedAt to nowUTC when zero.
func NormalizeLocation(loc Location, nowUTC time.Time) (Location, error) {
	if err := ValidateLocation(loc); err != nil {
		return Location{}, err
	}
	loc.Place = strings.TrimSpace(loc.Place)
	loc.Timezone = strings.TrimSpace(loc.Timezone)
	loc.Source = strings.TrimSpace(loc.Source)
	if loc.UpdatedAt.IsZero() {
		loc.UpdatedAt = nowUTC.UTC()
	} else {
		loc.UpdatedAt = loc.UpdatedAt.UTC()
	}
	return loc, nil
}

// DistanceMeters returns the great-circle haversine distance in meters between two WGS84 coordinate pairs.
func DistanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
	toRad := math.Pi / 180.0
	dLat := (lat2 - lat1) * toRad
	dLon := (lon2 - lon1) * toRad
	sinLat := math.Sin(dLat / 2)
	sinLon := math.Sin(dLon / 2)
	a := sinLat*sinLat + math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*sinLon*sinLon
	if a > 1 {
		a = 1
	}
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(a))
}
