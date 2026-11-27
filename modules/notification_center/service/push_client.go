package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

const defaultNotificationsURL = "https://notificacion.rutasegurascz.com/api/v1/notifications/send"

var ErrPushNotConfigured = errors.New("servicio de notificaciones sin URL o el tenant sin API key")

// ExternalPushClient envía push por el servicio de notificaciones HTTP (el mismo que usaba motos-socket).
type ExternalPushClient interface {
	Send(ctx context.Context, message ExternalPushMessage) error
}

type ExternalPushMessage struct {
	APIKey   string
	UserID   string
	Title    string
	Body     string
	Priority string
	Data     map[string]string
}

type externalPushClient struct {
	url    string
	client *http.Client
}

func NewExternalPushClient() ExternalPushClient {
	url := os.Getenv("NOTIFICATIONS_URL")
	if url == "" {
		url = defaultNotificationsURL
	}
	return &externalPushClient{url: url, client: &http.Client{Timeout: 5 * time.Second}}
}

// El servicio espera data como string JSON, no como objeto.
type externalPushPayload struct {
	UserID   string `json:"user_id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Priority string `json:"priority"`
	Data     string `json:"data"`
}

func (c *externalPushClient) Send(ctx context.Context, message ExternalPushMessage) error {
	if c.url == "" || message.APIKey == "" {
		return ErrPushNotConfigured
	}

	data, err := json.Marshal(message.Data)
	if err != nil {
		return fmt.Errorf("serializando data: %w", err)
	}
	payload, err := json.Marshal(externalPushPayload{
		UserID:   message.UserID,
		Title:    message.Title,
		Body:     message.Body,
		Priority: message.Priority,
		Data:     string(data),
	})
	if err != nil {
		return fmt.Errorf("serializando payload: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-API-Key", message.APIKey)

	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return fmt.Errorf("servicio de notificaciones respondió %d: %s", response.StatusCode, body)
	}
	return nil
}

func pushPriority(level string) string {
	if level == "info" {
		return "normal"
	}
	return "high"
}
