package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const photonSearchBody = `{"features":[
  {"geometry":{"coordinates":[-63.18117,-17.78629]},"properties":{"name":"Plaza 24 de Septiembre","street":"Calle Libertad","housenumber":"1","city":"Santa Cruz de la Sierra","country":"Bolivia"}},
  {"geometry":{"coordinates":[-63.2]},"properties":{"name":"sin latitud"}},
  {"geometry":{"coordinates":[-63.1,-17.7]},"properties":{}}
]}`

func photonServer(t *testing.T, body string, status int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func TestPhotonSearchBuildsLabelsAndSkipsIncompleteFeatures(t *testing.T) {
	server := photonServer(t, photonSearchBody, http.StatusOK)
	defer server.Close()

	places, err := NewPhotonGeocoder(server.Client(), server.URL).Search(context.Background(), "plaza  24", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(places) != 1 {
		t.Fatalf("se esperaba 1 lugar, llegaron %d", len(places))
	}
	want := "Plaza 24 de Septiembre, Calle Libertad 1, Santa Cruz de la Sierra, Bolivia"
	if places[0].Label != want || places[0].Latitude != -17.78629 || places[0].Longitude != -63.18117 {
		t.Fatalf("lugar inesperado: %+v", places[0])
	}
}

func TestPhotonReportsProviderFailure(t *testing.T) {
	server := photonServer(t, "boom", http.StatusBadGateway)
	defer server.Close()

	_, err := NewPhotonGeocoder(server.Client(), server.URL).Search(context.Background(), "plaza", nil)
	if !errors.Is(err, ErrGeocoderFailed) {
		t.Fatalf("se esperaba ErrGeocoderFailed, llegó %v", err)
	}
}

func TestGeocodersRejectBadInputWithoutCallingProvider(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer server.Close()

	photon := NewPhotonGeocoder(server.Client(), server.URL)
	if _, err := photon.Search(context.Background(), "   ", nil); !errors.Is(err, ErrEmptyQuery) {
		t.Errorf("consulta vacía: %v", err)
	}
	if _, err := photon.Reverse(context.Background(), Coordinate{Latitude: 95, Longitude: 0}); !errors.Is(err, ErrInvalidLocation) {
		t.Errorf("latitud fuera de rango: %v", err)
	}
	if called {
		t.Fatal("no debía llamar al proveedor")
	}
}

func TestNominatimReverseAndThrottle(t *testing.T) {
	server := photonServer(t, `{"display_name":"Av. Cañoto, Santa Cruz","lat":"-17.78","lon":"-63.18"}`, http.StatusOK)
	defer server.Close()

	geocoder := NewNominatimGeocoder(server.Client(), server.URL)
	var slept []time.Duration
	clock := time.Now()
	geocoder.now = func() time.Time { return clock }
	geocoder.sleep = func(d time.Duration) { slept = append(slept, d); clock = clock.Add(d) }

	for i := 0; i < 2; i++ {
		place, err := geocoder.Reverse(context.Background(), Coordinate{Latitude: -17.78, Longitude: -63.18})
		if err != nil || place == nil || place.Label != "Av. Cañoto, Santa Cruz" {
			t.Fatalf("resultado inesperado: %+v, %v", place, err)
		}
	}
	if len(slept) != 1 || slept[0] <= 0 || slept[0] > nominatimMinInterval {
		t.Fatalf("la segunda consulta debía esperar hasta completar un segundo: %v", slept)
	}
}

type stubGeocoder struct {
	places      []Place
	err         error
	searchCalls int
	reverseCall int
}

func (s *stubGeocoder) Search(context.Context, string, *Coordinate) ([]Place, error) {
	s.searchCalls++
	return s.places, s.err
}

func (s *stubGeocoder) Reverse(context.Context, Coordinate) (*Place, error) {
	s.reverseCall++
	if s.err != nil || len(s.places) == 0 {
		return nil, s.err
	}
	return &s.places[0], nil
}

func TestFallbackUsesBackupOnErrorOrEmpty(t *testing.T) {
	backup := &stubGeocoder{places: []Place{{Label: "respaldo"}}}
	for name, primary := range map[string]*stubGeocoder{
		"error": {err: ErrGeocoderFailed},
		"vacío": {},
	} {
		places, err := NewFallbackGeocoder(primary, backup).Search(context.Background(), "x", nil)
		if err != nil || len(places) != 1 || places[0].Label != "respaldo" {
			t.Errorf("%s: resultado inesperado %v, %v", name, places, err)
		}
	}
}

func TestFallbackDoesNotRetryUserErrors(t *testing.T) {
	backup := &stubGeocoder{places: []Place{{Label: "respaldo"}}}
	primary := &stubGeocoder{err: ErrEmptyQuery}
	if _, err := NewFallbackGeocoder(primary, backup).Search(context.Background(), "", nil); !errors.Is(err, ErrEmptyQuery) {
		t.Fatalf("se esperaba ErrEmptyQuery, llegó %v", err)
	}
	if backup.searchCalls != 0 {
		t.Fatal("un error del usuario no debe reintentarse en el respaldo")
	}
}

func TestCacheAvoidsRepeatedLookups(t *testing.T) {
	inner := &stubGeocoder{places: []Place{{Label: "Calle 1", Latitude: -17.78, Longitude: -63.18}}}
	cached := NewCachedGeocoder(inner, NewMemoryCache())

	for i := 0; i < 3; i++ {
		if _, err := cached.Search(context.Background(), "  Plaza  ", nil); err != nil {
			t.Fatal(err)
		}
	}
	if inner.searchCalls != 1 {
		t.Fatalf("la búsqueda debía consultarse una vez, fueron %d", inner.searchCalls)
	}

	// Dos puntos a pocos metros comparten dirección.
	_, _ = cached.Reverse(context.Background(), Coordinate{Latitude: -17.780001, Longitude: -63.180001})
	_, _ = cached.Reverse(context.Background(), Coordinate{Latitude: -17.780002, Longitude: -63.180002})
	if inner.reverseCall != 1 {
		t.Fatalf("la dirección debía consultarse una vez, fueron %d", inner.reverseCall)
	}
}

func TestCacheRemembersMissesAndSkipsErrors(t *testing.T) {
	empty := &stubGeocoder{}
	cached := NewCachedGeocoder(empty, NewMemoryCache())
	for i := 0; i < 2; i++ {
		if place, err := cached.Reverse(context.Background(), Coordinate{Latitude: 1, Longitude: 1}); place != nil || err != nil {
			t.Fatalf("sin resultado esperado: %v, %v", place, err)
		}
	}
	if empty.reverseCall != 1 {
		t.Fatalf("el punto sin dirección debía recordarse, consultas: %d", empty.reverseCall)
	}

	failing := &stubGeocoder{err: ErrGeocoderFailed}
	cachedFailing := NewCachedGeocoder(failing, NewMemoryCache())
	for i := 0; i < 2; i++ {
		_, _ = cachedFailing.Search(context.Background(), "x", nil)
	}
	if failing.searchCalls != 2 {
		t.Fatalf("los errores no se guardan en caché, consultas: %d", failing.searchCalls)
	}
}
