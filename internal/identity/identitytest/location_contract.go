package identitytest

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/identity"
)

// LocationsContract runs the contract of identity.Locations against the paired-owner store returned by newStore.
func LocationsContract(t *testing.T, newStore func(*testing.T) (identity.Locations, string)) {
	t.Helper()
	scenarios := []struct {
		name string
		run  func(t *testing.T, store identity.Locations, ownerID string)
	}{
		{name: "get_unset_returns_false", run: locationGetUnset},
		{name: "set_update_and_clear_round_trip", run: locationSetUpdateClear},
		{name: "set_rejects_invalid_coordinates_and_timezone", run: locationRejectsInvalid},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			store, ownerID := newStore(t)
			scenario.run(t, store, ownerID)
		})
	}
}

func locationGetUnset(t *testing.T, store identity.Locations, ownerID string) {
	t.Helper()
	got, ok, err := store.GetLocation(t.Context(), ownerID)
	if err != nil {
		t.Fatalf("GetLocation(unset) = %v; want nil", err)
	}
	if ok || got != (identity.Location{}) {
		t.Errorf("GetLocation(unset) = (%+v, %v); want zero, false", got, ok)
	}
	if gotBlank, okBlank, err := store.GetLocation(t.Context(), "  "); err != nil || okBlank || gotBlank != (identity.Location{}) {
		t.Errorf("GetLocation(blank) = (%+v, %v, %v); want zero, false, nil", gotBlank, okBlank, err)
	}
}

func mustGetLocation(t *testing.T, store identity.Locations, ownerID string) identity.Location {
	t.Helper()
	got, ok, err := store.GetLocation(t.Context(), ownerID)
	if err != nil || !ok {
		t.Fatalf("GetLocation(%q) = (%+v, %v, %v); want ok=true", ownerID, got, ok, err)
	}
	return got
}

func sameFix(got, want identity.Location) bool {
	return got.Latitude == want.Latitude &&
		got.Longitude == want.Longitude &&
		got.AccuracyMeters == want.AccuracyMeters &&
		got.Place == want.Place &&
		got.Timezone == want.Timezone &&
		got.Source == want.Source
}

func locationSetUpdateClear(t *testing.T, store identity.Locations, ownerID string) {
	t.Helper()
	first := identity.Location{
		Latitude:       -23.55052,
		Longitude:      -46.633308,
		AccuracyMeters: 18.5,
		Place:          "São Paulo, Brazil",
		Timezone:       "America/Sao_Paulo",
		Source:         "telegram_pin",
	}
	if err := store.SetLocation(t.Context(), ownerID, first); err != nil {
		t.Fatalf("SetLocation(first) = %v; want nil", err)
	}
	got := mustGetLocation(t, store, ownerID)
	if !sameFix(got, first) || got.UpdatedAt.IsZero() {
		t.Errorf("GetLocation(first) = %+v; want %+v with non-zero UpdatedAt", got, first)
	}

	secondTime := time.Date(2026, 12, 31, 14, 45, 0, 0, time.UTC)
	second := identity.Location{
		Latitude:       -34.6037,
		Longitude:      -58.3816,
		AccuracyMeters: 5.0,
		Place:          "Buenos Aires, Argentina",
		Timezone:       "America/Argentina/Buenos_Aires",
		Source:         "owner_tool",
		UpdatedAt:      secondTime,
	}
	if err := store.SetLocation(t.Context(), ownerID, second); err != nil {
		t.Fatalf("SetLocation(second) = %v; want nil", err)
	}
	got2 := mustGetLocation(t, store, ownerID)
	if !sameFix(got2, second) || !got2.UpdatedAt.Equal(secondTime) {
		t.Errorf("GetLocation(second) = %+v; want %+v", got2, second)
	}

	assertClearLocation(t, store, ownerID)
}

func assertClearLocation(t *testing.T, store identity.Locations, ownerID string) {
	t.Helper()
	for _, target := range []string{ownerID, ownerID, ""} {
		if err := store.ClearLocation(t.Context(), target); err != nil {
			t.Fatalf("ClearLocation(%q) = %v; want nil", target, err)
		}
	}
	after, ok, err := store.GetLocation(t.Context(), ownerID)
	if err != nil || ok || after != (identity.Location{}) {
		t.Errorf("GetLocation(after clear) = (%+v, %v, %v); want zero, false, nil", after, ok, err)
	}
}

func locationRejectsInvalid(t *testing.T, store identity.Locations, ownerID string) {
	t.Helper()
	for _, bad := range []identity.Location{
		{Latitude: 95, Longitude: 0},
		{Latitude: 0, Longitude: -190},
		{Latitude: math.NaN(), Longitude: 0},
		{Latitude: 0, Longitude: 0, AccuracyMeters: -1},
		{Latitude: 0, Longitude: 0, Timezone: "Invalid/Zone"},
	} {
		if err := store.SetLocation(t.Context(), ownerID, bad); !errors.Is(err, identity.ErrInvalidLocation) {
			t.Errorf("SetLocation(%+v) = %v; want ErrInvalidLocation", bad, err)
		}
	}
	if err := store.SetLocation(t.Context(), " ", identity.Location{Latitude: 1, Longitude: 2}); !errors.Is(err, identity.ErrInvalidLocation) {
		t.Errorf("SetLocation(blank userID) = %v; want ErrInvalidLocation", err)
	}
	got, ok, err := store.GetLocation(t.Context(), ownerID)
	if err != nil || ok || got != (identity.Location{}) {
		t.Errorf("GetLocation(after invalid puts) = (%+v, %v, %v); want zero, false, nil", got, ok, err)
	}
}
