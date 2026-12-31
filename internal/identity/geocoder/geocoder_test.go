package geocoder_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/geocoder"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestGeocoderNewRejectsNilTransport(t *testing.T) {
	t.Parallel()
	if _, err := geocoder.New(nil); !errors.Is(err, geocoder.ErrNilTransport) {
		t.Fatalf("New(nil) = %v; want ErrNilTransport", err)
	}
}

func TestGeocoderForwardAndCommaFallback(t *testing.T) {
	t.Parallel()
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("missing User-Agent on %s", r.URL)
		}
		q := r.URL.Query().Get("name")
		switch q {
		case "São Paulo, Brazil":
			return jsonResponse(http.StatusOK, `{"results":[]}`), nil
		case "São Paulo":
			return jsonResponse(http.StatusOK, `{"results":[
				{"name":"São Paulo","admin1":"Lisbon","country":"Portugal","latitude":38.7,"longitude":-9.1,"timezone":"Europe/Lisbon"},
				{"name":"São Paulo","admin1":"São Paulo","country":"Brazil","latitude":-23.5505,"longitude":-46.6333,"timezone":"America/Sao_Paulo"}
			]}`), nil
		case "NowhereVille":
			return jsonResponse(http.StatusOK, `{"results":[]}`), nil
		default:
			return jsonResponse(http.StatusInternalServerError, `{}`), nil
		}
	})
	client, err := geocoder.New(rt, geocoder.WithBaseURLs("https://fwd.test", "https://tz.test", "https://rev.test"))
	if err != nil {
		t.Fatal(err)
	}

	loc, err := client.Forward(t.Context(), "  São Paulo, Brazil ")
	if err != nil {
		t.Fatalf("Forward(São Paulo, Brazil) = %v", err)
	}
	if loc.Place != "São Paulo, Brazil" || loc.Timezone != "America/Sao_Paulo" || loc.Latitude != -23.5505 || loc.Longitude != -46.6333 {
		t.Fatalf("Forward(São Paulo, Brazil) = %+v", loc)
	}

	if _, err := client.Forward(t.Context(), " "); !errors.Is(err, geocoder.ErrNotFound) {
		t.Errorf("Forward(blank) = %v; want ErrNotFound", err)
	}
	if _, err := client.Forward(t.Context(), "NowhereVille"); !errors.Is(err, geocoder.ErrNotFound) {
		t.Errorf("Forward(NowhereVille) = %v; want ErrNotFound", err)
	}
	if _, err := client.Forward(t.Context(), "ServerBoom"); err == nil {
		t.Error("Forward(ServerBoom) = nil; want HTTP 500 error")
	}
}

func TestGeocoderReverseAndGracefulDegradation(t *testing.T) {
	t.Parallel()
	failNominatim := false
	failForecast := false
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "tz.test":
			if failForecast {
				return jsonResponse(http.StatusBadGateway, `bad`), nil
			}
			return jsonResponse(http.StatusOK, `{"timezone":"America/Argentina/Buenos_Aires"}`), nil
		case "rev.test":
			if failNominatim {
				return jsonResponse(http.StatusTooManyRequests, `rate limit`), nil
			}
			return jsonResponse(http.StatusOK, `{"name":"Buenos Aires","address":{"city":"Buenos Aires","state":"Buenos Aires","country":"Argentina"}}`), nil
		default:
			return jsonResponse(http.StatusNotFound, `{}`), nil
		}
	})
	client, err := geocoder.New(rt, geocoder.WithBaseURLs("https://fwd.test", "https://tz.test", "https://rev.test"))
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := client.Reverse(t.Context(), 99, 0); !errors.Is(err, identity.ErrInvalidLocation) {
		t.Fatalf("Reverse(invalid lat) = %v; want ErrInvalidLocation", err)
	}

	place, tz, err := client.Reverse(t.Context(), -34.6037, -58.3816)
	if err != nil || place != "Buenos Aires, Argentina" || tz != "America/Argentina/Buenos_Aires" {
		t.Fatalf("Reverse(both ok) = (%q, %q, %v)", place, tz, err)
	}

	failNominatim = true
	placeOnlyTZ, tzOnly, err := client.Reverse(t.Context(), -34.6037, -58.3816)
	if err != nil || placeOnlyTZ != "" || tzOnly != "America/Argentina/Buenos_Aires" {
		t.Fatalf("Reverse(nominatim down) = (%q, %q, %v); want timezone preserved", placeOnlyTZ, tzOnly, err)
	}

	failForecast = true
	if _, _, err := client.Reverse(t.Context(), -34.6037, -58.3816); err == nil {
		t.Fatal("Reverse(both down) = nil; want error")
	}
}
