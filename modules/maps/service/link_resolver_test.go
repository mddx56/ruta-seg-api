package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestGoogleLinkPolicy(t *testing.T) {
	policy := NewGoogleLinkPolicy()
	tests := []struct {
		link    string
		allowed bool
	}{
		{"https://maps.app.goo.gl/AbCdEf123", true},
		{"https://goo.gl/maps/AbCdEf123", true},
		{"https://www.google.com/maps/place/Plaza/@-17.78,-63.18,17z", true},
		{"https://www.google.com.bo/maps?q=-17.78,-63.18", true},
		{"https://maps.google.com/?q=-17.78,-63.18", true},
		{"http://maps.app.goo.gl/AbCdEf123", false},
		{"https://goo.gl/other/path", false},
		{"https://www.google.com/search?q=maps", false},
		{"https://google.com.evil.example/maps", false},
		{"https://evil.example/maps.app.goo.gl", false},
		{"https://maps.app.goo.gl@evil.example/x", false},
		{"https://maps.app.goo.gl:8443/x", false},
		{"https://127.0.0.1/maps", false},
		{"https://169.254.169.254/latest/meta-data", false},
		{"ftp://maps.app.goo.gl/x", false},
	}
	for _, test := range tests {
		err := policy.Allow(mustParse(t, test.link))
		if test.allowed && err != nil {
			t.Errorf("%s debía permitirse: %v", test.link, err)
		}
		if !test.allowed && !errors.Is(err, ErrLinkNotAllowed) {
			t.Errorf("%s debía rechazarse, llegó %v", test.link, err)
		}
	}
}

type allowAllPolicy struct{}

func (allowAllPolicy) Allow(*url.URL) error { return nil }

type rejectHostPolicy struct{ blocked string }

func (p rejectHostPolicy) Allow(target *url.URL) error {
	if target.Host == p.blocked {
		return ErrLinkNotAllowed
	}
	return nil
}

func testClient() *http.Client {
	return &http.Client{
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func TestResolveFollowsRedirectsAndStops(t *testing.T) {
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer final.Close()
	middle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, final.URL+"/maps/@-17.78,-63.18,15z", http.StatusFound)
	}))
	defer middle.Close()
	start := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, middle.URL+"/hop", http.StatusMovedPermanently)
	}))
	defer start.Close()

	resolver := NewLinkResolver(allowAllPolicy{}, testClient(), 3)
	got, err := resolver.Resolve(context.Background(), start.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got != final.URL+"/maps/@-17.78,-63.18,15z" {
		t.Fatalf("dirección final inesperada: %s", got)
	}
}

func TestResolveResolvesRelativeLocations(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/short" {
			http.Redirect(w, r, "/maps/place/-17.78,-63.18", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	got, err := NewLinkResolver(allowAllPolicy{}, testClient(), 3).Resolve(context.Background(), server.URL+"/short")
	if err != nil || got != server.URL+"/maps/place/-17.78,-63.18" {
		t.Fatalf("resultado inesperado: %q, %v", got, err)
	}
}

func TestResolveCapsRedirectLoops(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, server.URL+"/again", http.StatusFound)
	}))
	defer server.Close()

	_, err := NewLinkResolver(allowAllPolicy{}, testClient(), 3).Resolve(context.Background(), server.URL)
	if !errors.Is(err, ErrTooManyRedirects) {
		t.Fatalf("se esperaba ErrTooManyRedirects, llegó %v", err)
	}
}

func TestResolveRejectsRedirectsToBlockedHosts(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer target.Close()
	start := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer start.Close()

	policy := rejectHostPolicy{blocked: mustParse(t, target.URL).Host}
	_, err := NewLinkResolver(policy, testClient(), 3).Resolve(context.Background(), start.URL)
	if !errors.Is(err, ErrLinkNotAllowed) {
		t.Fatalf("se esperaba ErrLinkNotAllowed, llegó %v", err)
	}
}

func TestResolveRejectsInvalidInput(t *testing.T) {
	resolver := NewLinkResolver(NewGoogleLinkPolicy(), testClient(), 3)
	for _, raw := range []string{"", "no es un enlace", "https://evil.example/maps"} {
		if _, err := resolver.Resolve(context.Background(), raw); !errors.Is(err, ErrLinkNotAllowed) {
			t.Errorf("%q debía rechazarse con ErrLinkNotAllowed, llegó %v", raw, err)
		}
	}
}

func TestRejectPrivateAddress(t *testing.T) {
	for _, address := range []string{"127.0.0.1:443", "10.0.0.5:443", "192.168.1.9:443", "169.254.169.254:443", "[::1]:443"} {
		if err := rejectPrivateAddress("tcp", address, nil); err == nil {
			t.Errorf("%s debía bloquearse", address)
		}
	}
	if err := rejectPrivateAddress("tcp", "142.250.1.1:443", nil); err != nil {
		t.Errorf("una IP pública no debía bloquearse: %v", err)
	}
}

func TestRateLimiter(t *testing.T) {
	limiter := NewRateLimiter(2, time.Minute)
	current := time.Now()
	limiter.now = func() time.Time { return current }

	if !limiter.Allow("a") || !limiter.Allow("a") {
		t.Fatal("las dos primeras solicitudes deben pasar")
	}
	if limiter.Allow("a") {
		t.Fatal("la tercera dentro de la ventana debe rechazarse")
	}
	if !limiter.Allow("b") {
		t.Fatal("otra clave no debe verse afectada")
	}
	current = current.Add(2 * time.Minute)
	if !limiter.Allow("a") {
		t.Fatal("pasada la ventana debe volver a permitir")
	}
}
