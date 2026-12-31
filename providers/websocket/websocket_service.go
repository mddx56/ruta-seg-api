package websocket

import (
	"context"
	"sync"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/Caknoooo/go-gin-clean-starter/providers/devicestate"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
)

type WebsocketService interface {
	RunHub()
	GetHub() *Hub
	// BroadcastToUsers toma el tenant de ctx para decidir qué admins reciben además el evento.
	BroadcastToUsers(ctx context.Context, userIDs []string, payload []byte)
	BroadcastToAll(payload []byte)
	BroadcastPosition(tenantID string, userIDs []string, data DevicePositionData)
	// BroadcastToTopic envía payload a los clientes públicos suscritos a topic
	// (usado por el canal público de micros en ruta, sin pasar por Redis: solo llega
	// a los clientes conectados a esta misma instancia — ver RouteEventPublisher para
	// el fan-out entre instancias).
	BroadcastToTopic(topic string, payload []byte)
}

type websocketService struct {
	hub *Hub

	broadcastMu       sync.Mutex
	lastBroadcastByID map[string]time.Time // acotado por cantidad de IMEIs de la flota, no por conexiones

	liveness    redisProvider.DeviceLivenessCache // nil si Redis no está disponible
	stateConfig devicestate.Config
}

func NewWebsocketService(hub *Hub, liveness redisProvider.DeviceLivenessCache, stateConfig devicestate.Config) WebsocketService {
	return &websocketService{
		hub:               hub,
		lastBroadcastByID: make(map[string]time.Time),
		liveness:          liveness,
		stateConfig:       stateConfig,
	}
}

func (s *websocketService) RunHub() {
	s.hub.Run()
}

func (s *websocketService) GetHub() *Hub {
	return s.hub
}

func (s *websocketService) BroadcastToUsers(ctx context.Context, userIDs []string, payload []byte) {
	var tenantID string
	if id, ok := tenant.FromContext(ctx); ok {
		tenantID = id.String()
	}
	msg := &Message{
		TargetUsers: userIDs,
		IsGlobal:    false,
		Payload:     payload,
		TenantID:    tenantID,
	}
	s.hub.Broadcast <- msg
}

func (s *websocketService) BroadcastToAll(payload []byte) {
	msg := &Message{
		IsGlobal: true,
		Payload:  payload,
	}
	s.hub.Broadcast <- msg
}

func (s *websocketService) BroadcastToTopic(topic string, payload []byte) {
	s.hub.TopicBroadcast <- &TopicMessage{
		Topic:   topic,
		Payload: payload,
	}
}
