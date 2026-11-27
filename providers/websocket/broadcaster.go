package websocket

import (
	"context"
	"encoding/json"
	"log"
	"time"

	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
)

const offlineLockTTL = 5 * time.Second

type DevicePositionEvent struct {
	Event string             `json:"event"`
	Data  DevicePositionData `json:"data"`
}

type DevicePositionData struct {
	IMEI       string    `json:"imei"`
	VehicleID  string    `json:"vehicle_id,omitempty"`
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	Speed      int       `json:"speed"`
	Course     int       `json:"course"`
	DeviceTime time.Time `json:"device_time"`
	ServerTime time.Time `json:"server_time"`
	Battery    *float64  `json:"battery,omitempty"`
	Ignition   *bool     `json:"ignition,omitempty"`
	Satellites *int      `json:"satellites,omitempty"`
	Category   string    `json:"category"`
}

const broadcastThrottleWindow = 3 * time.Second

func (s *websocketService) BroadcastPosition(tenantID string, userIDs []string, data DevicePositionData) {
	data.Category = resolveCategory(data.Speed, data.Ignition)

	event := DevicePositionEvent{
		Event: "DEVICE_UPDATED",
		Data:  data,
	}

	payload, err := json.Marshal(event)
	if err != nil {
		log.Println("ws: error marshaling position event:", err)
		return
	}

	s.touchLiveness(data.IMEI, payload)

	if !s.allowBroadcast(data.IMEI) {
		return
	}

	s.hub.Broadcast <- &Message{
		TargetUsers: userIDs,
		IsGlobal:    false,
		Payload:     payload,
		VehicleID:   data.VehicleID,
		TenantID:    tenantID,
	}
}

func (s *websocketService) touchLiveness(imei string, lastEventPayload []byte) {
	if s.liveness == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := s.liveness.Touch(ctx, imei, lastEventPayload); err != nil {
			log.Println("ws: error actualizando liveness de", imei, ":", err)
		}
	}()
}

func (s *websocketService) allowBroadcast(imei string) bool {
	now := time.Now()

	s.broadcastMu.Lock()
	defer s.broadcastMu.Unlock()

	if last, ok := s.lastBroadcastByID[imei]; ok && now.Sub(last) < broadcastThrottleWindow {
		return false
	}
	s.lastBroadcastByID[imei] = now
	return true
}

func resolveCategory(speed int, ignition *bool) string {
	const minMovingSpeed = 5

	if speed > minMovingSpeed {
		return "live"
	}
	if ignition != nil && *ignition {
		return "idling"
	}
	return "parked"
}

func StartOfflineWatcher(ctx context.Context, redisSvc redisProvider.RedisService, liveness redisProvider.DeviceLivenessCache, ownerCache redisProvider.DeviceOwnerCache, hub *Hub) {
	if err := redisSvc.Client().ConfigSet(ctx, "notify-keyspace-events", "Ex").Err(); err != nil {
		log.Printf("[offline-watcher] no se pudo habilitar notify-keyspace-events: %v (si Redis lo tiene deshabilitado, el detector de offline no funcionará)", err)
	}

	pubsub := redisSvc.Client().PSubscribe(ctx, "__keyevent@0__:expired")

	go func() {
		defer pubsub.Close()
		for msg := range pubsub.Channel() {
			imei, ok := redisProvider.LivenessIMEIFromKey(msg.Payload)
			if !ok {
				continue
			}
			handleDeviceExpired(ctx, redisSvc, liveness, ownerCache, hub, imei)
		}
	}()
}

func handleDeviceExpired(ctx context.Context, redisSvc redisProvider.RedisService, liveness redisProvider.DeviceLivenessCache, ownerCache redisProvider.DeviceOwnerCache, hub *Hub, imei string) {
	claimed, err := redisSvc.Client().SetNX(ctx, "device:offline-lock:"+imei, "1", offlineLockTTL).Result()
	if err != nil || !claimed {
		return
	}

	lastPayload, ok := liveness.GetLastEventPayload(ctx, imei)
	if !ok {
		return
	}

	var event DevicePositionEvent
	if err := json.Unmarshal(lastPayload, &event); err != nil {
		log.Println("ws: snapshot de posición inválido para", imei, ":", err)
		return
	}
	event.Data.Category = "offline"

	payload, err := json.Marshal(event)
	if err != nil {
		log.Println("ws: error marshaling evento offline:", err)
		return
	}

	owner, _ := ownerCache.Get(ctx, imei)
	var userIDs []string
	if owner.UserID != "" {
		userIDs = []string{owner.UserID}
	}

	hub.Broadcast <- &Message{
		TargetUsers: userIDs,
		Payload:     payload,
		VehicleID:   event.Data.VehicleID,
		TenantID:    owner.TenantID,
	}
}
