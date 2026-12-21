// Package logger envía los logs de la API a stderr y a VictoriaLogs.
//
// Cubre tanto slog (con campos estructurados y tenant_id automático) como el
// paquete log estándar, para que los log.Printf existentes también lleguen.
package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
)

const (
	// DefaultURL es la ingesta de VictoriaLogs en el mismo servidor.
	DefaultURL = "http://127.0.0.1:9428/insert/jsonline?_time_field=timestamp&_msg_field=message&_stream_fields=service,level"

	flushInterval   = 2 * time.Second
	batchSize       = 200
	maxBuffered     = 5000
	warnEvery       = time.Minute
	disabledSetting = "off"
)

// ResolveURL decide a dónde enviar: VICTORIALOGS_URL manda ("off" apaga); sin ella, el servidor local, salvo en desarrollo.
func ResolveURL() string {
	switch value := strings.TrimSpace(os.Getenv("VICTORIALOGS_URL")); {
	case strings.EqualFold(value, disabledSetting):
		return ""
	case value != "":
		return value
	case os.Getenv("APP_ENV") == "localhost":
		return ""
	default:
		return DefaultURL
	}
}

type entry map[string]any

type shipper struct {
	url     string
	service string
	client  *http.Client

	mu       sync.Mutex
	buffer   []entry
	flushNow chan struct{}
	done     chan struct{}
	lastWarn time.Time
}

func newShipper(url, service string) *shipper {
	s := &shipper{
		url:      url,
		service:  service,
		client:   &http.Client{Timeout: 5 * time.Second},
		flushNow: make(chan struct{}, 1),
		done:     make(chan struct{}),
	}
	if url != "" {
		go s.loop()
	}
	return s
}

func (s *shipper) enqueue(e entry) {
	if s.url == "" {
		return
	}
	e["service"] = s.service

	s.mu.Lock()
	if len(s.buffer) >= maxBuffered {
		s.buffer = s.buffer[1:]
	}
	s.buffer = append(s.buffer, e)
	full := len(s.buffer) >= batchSize
	s.mu.Unlock()

	if full {
		select {
		case s.flushNow <- struct{}{}:
		default:
		}
	}
}

func (s *shipper) loop() {
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.flush()
		case <-s.flushNow:
			s.flush()
		case <-s.done:
			return
		}
	}
}

func (s *shipper) flush() {
	s.mu.Lock()
	batch := s.buffer
	s.buffer = nil
	s.mu.Unlock()
	if len(batch) == 0 {
		return
	}

	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	for _, e := range batch {
		_ = encoder.Encode(e)
	}

	response, err := s.client.Post(s.url, "application/stream+json", &body)
	if err == nil {
		defer response.Body.Close()
		if response.StatusCode >= 300 {
			err = fmt.Errorf("VictoriaLogs respondió %s", response.Status)
		}
	}
	if err != nil {
		s.warn(len(batch), err)
	}
}

// warn avisa por stderr (nunca por log, que volvería a encolar) como mucho una vez por minuto.
func (s *shipper) warn(dropped int, err error) {
	s.mu.Lock()
	due := time.Since(s.lastWarn) >= warnEvery
	if due {
		s.lastWarn = time.Now()
	}
	s.mu.Unlock()
	if due {
		fmt.Fprintf(os.Stderr, "[logger] no se pudieron enviar %d logs a VictoriaLogs: %v\n", dropped, err)
	}
}

// Logger es lo que Init devuelve para cerrar ordenadamente.
type Logger struct {
	shipper *shipper
}

// Stop envía lo que quede en el buffer.
func (l *Logger) Stop() {
	if l == nil || l.shipper.url == "" {
		return
	}
	close(l.shipper.done)
	l.shipper.flush()
}

// Init configura slog y el paquete log estándar. Con url vacía solo escribe en stderr.
func Init(service, url string) *Logger {
	s := newShipper(url, service)

	slog.SetDefault(slog.New(&handler{
		next:    slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}),
		shipper: s,
	}))
	log.SetOutput(&stdlibWriter{shipper: s, out: os.Stderr})

	return &Logger{shipper: s}
}

type handler struct {
	next    slog.Handler
	shipper *shipper
	attrs   []slog.Attr
	group   string
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *handler) Handle(ctx context.Context, record slog.Record) error {
	if tenantID, ok := tenant.FromContext(ctx); ok {
		record.AddAttrs(slog.String("tenant_id", tenantID.String()))
	}

	e := entry{
		"timestamp": record.Time.UTC().Format(time.RFC3339Nano),
		"message":   record.Message,
		"level":     levelName(record.Level),
	}
	for _, attr := range h.attrs {
		e[attr.Key] = attr.Value.Resolve().String()
	}
	record.Attrs(func(attr slog.Attr) bool {
		e[h.prefix(attr.Key)] = attr.Value.Resolve().String()
		return true
	})
	h.shipper.enqueue(e)

	return h.next.Handle(ctx, record)
}

func (h *handler) prefix(key string) string {
	if h.group == "" {
		return key
	}
	return h.group + "." + key
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	merged := append(append([]slog.Attr{}, h.attrs...), attrs...)
	return &handler{next: h.next.WithAttrs(attrs), shipper: h.shipper, attrs: merged, group: h.group}
}

func (h *handler) WithGroup(name string) slog.Handler {
	group := name
	if h.group != "" {
		group = h.group + "." + name
	}
	return &handler{next: h.next.WithGroup(name), shipper: h.shipper, attrs: h.attrs, group: group}
}

func levelName(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "error"
	case level >= slog.LevelWarn:
		return "warn"
	case level >= slog.LevelInfo:
		return "info"
	default:
		return "debug"
	}
}

// stdlibWriter recibe las líneas del paquete log estándar, las deja en stderr, como antes, y las envía con el nivel que sugiere su etiqueta.
type stdlibWriter struct {
	shipper *shipper
	out     io.Writer
}

func (w *stdlibWriter) Write(p []byte) (int, error) {
	line := strings.TrimRight(string(p), "\r\n")
	w.shipper.enqueue(entry{
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
		"message":   line,
		"level":     levelOfLine(line),
	})
	return w.out.Write(p)
}

// levelOfLine toma el nivel de las etiquetas que ya usa el código: [error], [audit] (fallo al auditar) y [warn].
func levelOfLine(line string) string {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "[error]"), strings.Contains(lower, "[audit]"), strings.Contains(lower, "panic"):
		return "error"
	case strings.Contains(lower, "[warn]"):
		return "warn"
	default:
		return "info"
	}
}
