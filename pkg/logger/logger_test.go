package logger

import (
	"bufio"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
)

func collect(t *testing.T) (*httptest.Server, func() []map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var received []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scanner := bufio.NewScanner(r.Body)
		for scanner.Scan() {
			var line map[string]any
			if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
				t.Errorf("línea inválida: %v", err)
				continue
			}
			mu.Lock()
			received = append(received, line)
			mu.Unlock()
		}
	}))
	t.Cleanup(server.Close)
	return server, func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]any{}, received...)
	}
}

func TestSlogShipsStructuredFieldsAndTenant(t *testing.T) {
	server, received := collect(t)
	instance := Init("ruta-seg-api", server.URL)

	tenantID := uuid.New()
	ctx := tenant.WithTenant(context.Background(), tenantID)
	slog.WarnContext(ctx, "instalación rechazada", "imei", "111", "reason", "ya instalado")
	instance.Stop()

	lines := received()
	if len(lines) != 1 {
		t.Fatalf("se esperaba 1 línea, llegaron %d", len(lines))
	}
	line := lines[0]
	want := map[string]string{
		"service":   "ruta-seg-api",
		"level":     "warn",
		"message":   "instalación rechazada",
		"imei":      "111",
		"reason":    "ya instalado",
		"tenant_id": tenantID.String(),
	}
	for key, value := range want {
		if line[key] != value {
			t.Errorf("%s = %v, se esperaba %q", key, line[key], value)
		}
	}
	if line["timestamp"] == nil {
		t.Error("falta timestamp")
	}
}

func TestStdlibLogLevelsFromTags(t *testing.T) {
	cases := map[string]string{
		"[error] boom":                        "error",
		"[audit] no se pudo registrar":        "error",
		"[warn] algo raro":                    "warn",
		"Swagger UI is available at /swagger": "info",
	}
	for line, want := range cases {
		if got := levelOfLine(line); got != want {
			t.Errorf("%q -> %s, se esperaba %s", line, got, want)
		}
	}
}

func TestDisabledWhenURLEmpty(t *testing.T) {
	instance := Init("ruta-seg-api", "")
	slog.Info("no debe enviarse a ningún lado")
	instance.Stop()
}

func TestResolveURL(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("VICTORIALOGS_URL", "")
	if ResolveURL() != DefaultURL {
		t.Error("sin variable debe usar el servidor local")
	}
	t.Setenv("VICTORIALOGS_URL", "OFF")
	if ResolveURL() != "" {
		t.Error("off debe apagar el envío")
	}
	t.Setenv("VICTORIALOGS_URL", "http://otro:9428/x")
	if ResolveURL() != "http://otro:9428/x" {
		t.Error("la variable debe mandar")
	}
	t.Setenv("VICTORIALOGS_URL", "")
	t.Setenv("APP_ENV", "localhost")
	if ResolveURL() != "" {
		t.Error("en desarrollo no se envía por defecto")
	}
}
