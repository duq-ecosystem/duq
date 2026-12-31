package identity

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestValidateNormalizeAndDistanceLocation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	norm, err := NormalizeLocation(Location{
		Latitude:       -23.5505,
		Longitude:      -46.6333,
		AccuracyMeters: 12.5,
		Place:          "  São Paulo, Brazil  ",
		Timezone:       " America/Sao_Paulo ",
		Source:         " telegram_pin ",
	}, now)
	if err != nil {
		t.Fatalf("NormalizeLocation(valid) = %v; want nil", err)
	}
	if norm.Place != "São Paulo, Brazil" || norm.Timezone != "America/Sao_Paulo" || norm.Source != "telegram_pin" || !norm.UpdatedAt.Equal(now) {
		t.Fatalf("NormalizeLocation(valid) = %+v", norm)
	}

	explicit := time.Date(2026, 12, 30, 9, 0, 0, 0, time.FixedZone("BRT", -3*3600))
	normExplicit, err := NormalizeLocation(Location{
		Latitude: 0, Longitude: 0, UpdatedAt: explicit,
	}, now)
	if err != nil || !normExplicit.UpdatedAt.Equal(explicit.UTC()) {
		t.Fatalf("NormalizeLocation(explicit time) = (%+v, %v)", normExplicit, err)
	}

	assertInvalidLocations(t, now)

	if d := DistanceMeters(-23.5505, -46.6333, -23.5505, -46.6333); d != 0 {
		t.Errorf("DistanceMeters(same) = %v; want 0", d)
	}
	spToFloria := DistanceMeters(-23.5505, -46.6333, -27.5954, -48.5480)
	if spToFloria < 480000 || spToFloria > 500000 {
		t.Errorf("DistanceMeters(SP, Florianópolis) = %v; want ~489km", spToFloria)
	}
}

func assertInvalidLocations(t *testing.T, now time.Time) {
	t.Helper()
	for _, bad := range []Location{
		{Latitude: -90.001, Longitude: 0},
		{Latitude: 90.001, Longitude: 0},
		{Latitude: math.NaN(), Longitude: 0},
		{Latitude: math.Inf(1), Longitude: 0},
		{Latitude: 0, Longitude: -180.001},
		{Latitude: 0, Longitude: 180.001},
		{Latitude: 0, Longitude: math.NaN()},
		{Latitude: 0, Longitude: math.Inf(-1)},
		{Latitude: 0, Longitude: 0, AccuracyMeters: -0.1},
		{Latitude: 0, Longitude: 0, AccuracyMeters: math.NaN()},
		{Latitude: 0, Longitude: 0, Timezone: "Mars/Olympus_Mons"},
	} {
		if err := ValidateLocation(bad); !errors.Is(err, ErrInvalidLocation) {
			t.Errorf("ValidateLocation(%+v) = %v; want ErrInvalidLocation", bad, err)
		}
		if _, err := NormalizeLocation(bad, now); !errors.Is(err, ErrInvalidLocation) {
			t.Errorf("NormalizeLocation(%+v) = %v; want ErrInvalidLocation", bad, err)
		}
	}
}
