package websocket

import (
	"log"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// Time allowed to write a message to the peer.
	writeWait = 10 * time.Second

	// Time allowed to read the next pong message from the peer.
	pongWait = 60 * time.Second

	// Send pings to peer with this period. Must be less than pongWait.
	pingPeriod = (pongWait * 9) / 10

	// Maximum message size allowed from peer.
	maxMessageSize = 512
)

// Client is a middleman between the websocket connection and the hub.
type Client struct {
	Hub *Hub

	// The websocket connection.
	Conn *websocket.Conn

	// User identifier for routing
	UserID string

	// TenantID del token: un admin solo recibe eventos de este tenant.
	TenantID string

	// Role, if needed
	Role string

	// Topic, si no está vacío, marca este cliente como un suscriptor público (sin
	// autenticación) de un canal por tema (p.ej. "route:<routeID>"), en vez de un
	// cliente autenticado ruteado por UserID.
	Topic string

	// AllowedVehicleIDs filtra qué DEVICE_UPDATED le llegan a un admin; nil significa sin filtro (recibe todos, como hoy).
	AllowedVehicleIDs map[string]bool

	// CloseCode y CloseReason, si CloseCode no es 0, se envían como cierre cuando el hub cierra Send.
	CloseCode   int
	CloseReason string

	// Buffered channel of outbound messages.
	Send chan []byte
}

// readPump pumps messages from the websocket connection to the hub.
func (c *Client) ReadPump() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("ws: panic recuperado en ReadPump: %v", r)
		}
	}()
	defer func() {
		c.Hub.Unregister <- c
		c.Conn.Close()
	}()
	c.Conn.SetReadLimit(maxMessageSize)
	_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error { _ = c.Conn.SetReadDeadline(time.Now().Add(pongWait)); return nil })
	for {
		_, _, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("error: %v", err)
			}
			break
		}
		// For this application, we don't expect messages from the client.
		// If they Send something, we ignore it.
	}
}

// writePump pumps messages from the hub to the websocket connection.
func (c *Client) WritePump() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("ws: panic recuperado en WritePump: %v", r)
		}
	}()
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.Conn.Close()
	}()
	for {
		select {
		case message, ok := <-c.Send:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				// The hub closed the channel.
				closePayload := []byte{}
				if c.CloseCode != 0 {
					closePayload = websocket.FormatCloseMessage(c.CloseCode, c.CloseReason)
				}
				_ = c.Conn.WriteMessage(websocket.CloseMessage, closePayload)
				return
			}

			w, err := c.Conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			_, _ = w.Write(message)

			// Add queued chat messages to the current websocket message.
			n := len(c.Send)
			for i := 0; i < n; i++ {
				_, _ = w.Write([]byte{'\n'})
				_, _ = w.Write(<-c.Send)
			}

			if err := w.Close(); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
