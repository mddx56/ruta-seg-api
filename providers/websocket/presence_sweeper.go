package websocket

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/providers/devicestate"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/google/uuid"
)

const (
	presenceSweepInterval = 5 * time.Second
	sweeperLockKey        = "device:sweeper:lock"
	sweeperLockTTL        = 12 * time.Second
)

type DeviceOwnerInfo struct {
	UserID    string
	VehicleID string
	TenantID  string
}

// DeviceOwnerLookup resuelve el dueño de un IMEI (con caché y fallback a la base de datos).
type DeviceOwnerLookup func(ctx context.Context, imei string) (DeviceOwnerInfo, bool)

// StartPresenceSweeper revisa cada 5 s el último momento en que cada IMEI envió cualquier trama
// y publica DEVICE_UPDATED cuando cambia entre online y offline. Reemplaza al detector basado en
// notificaciones de Redis: tras reiniciar la API o Redis, el primer barrido deja todo correcto.
func StartPresenceSweeper(
	ctx context.Context,
	redisSvc redisProvider.RedisService,
	presence redisProvider.DevicePresence,
	liveness redisProvider.DeviceLivenessCache,
	lookupOwner DeviceOwnerLookup,
	hub *Hub,
	config devicestate.Config,
) {
	instanceID := uuid.NewString()
	knownOnline := make(map[string]bool)

	go func() {
		ticker := time.NewTicker(presenceSweepInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !holdsSweeperLock(ctx, redisSvc, instanceID) {
					clear(knownOnline)
					continue
				}
				sweepPresence(ctx, presence, liveness, lookupOwner, hub, config, knownOnline)
			}
		}
	}()
}

func holdsSweeperLock(ctx context.Context, redisSvc redisProvider.RedisService, instanceID string) bool {
	client := redisSvc.Client()
	acquired, err := client.SetNX(ctx, sweeperLockKey, instanceID, sweeperLockTTL).Result()
	if err != nil {
		log.Printf("[presence-sweeper] error tomando el candado: %v", err)
		return false
	}
	if acquired {
		return true
	}
	if holder, err := client.Get(ctx, sweeperLockKey).Result(); err == nil && holder == instanceID {
		client.Expire(ctx, sweeperLockKey, sweeperLockTTL)
		return true
	}
	return false
}

func sweepPresence(
	ctx context.Context,
	presence redisProvider.DevicePresence,
	liveness redisProvider.DeviceLivenessCache,
	lookupOwner DeviceOwnerLookup,
	hub *Hub,
	config devicestate.Config,
	knownOnline map[string]bool,
) {
	lastSeenByIMEI, err := presence.All(ctx)
	if err != nil {
		log.Printf("[presence-sweeper] error leyendo last_seen: %v", err)
		return
	}

	now := time.Now()
	for imei, lastSeen := range lastSeenByIMEI {
		online := now.Sub(lastSeen) <= config.OfflineAfter
		previous, seen := knownOnline[imei]
		knownOnline[imei] = online
		if !seen || previous == online {
			continue
		}
		publishPresenceChange(ctx, liveness, lookupOwner, hub, imei, online)
	}
}

func publishPresenceChange(ctx context.Context, liveness redisProvider.DeviceLivenessCache, lookupOwner DeviceOwnerLookup, hub *Hub, imei string, online bool) {
	lastPayload, ok := liveness.GetLastEventPayload(ctx, imei)
	if !ok {
		log.Printf("[presence-sweeper] %s cambió a online=%v pero no tiene snapshot de posición", imei, online)
		return
	}

	var event DevicePositionEvent
	if err := json.Unmarshal(lastPayload, &event); err != nil {
		log.Printf("[presence-sweeper] snapshot inválido para %s: %v", imei, err)
		return
	}

	event.Data.Online = online
	if online {
		event.Data.Category = devicestate.CategoryParked
	} else {
		event.Data.Category = devicestate.CategoryOffline
	}

	payload, err := json.Marshal(event)
	if err != nil {
		log.Printf("[presence-sweeper] error serializando evento de %s: %v", imei, err)
		return
	}

	owner, found := lookupOwner(ctx, imei)
	if !found || owner.TenantID == "" {
		log.Printf("[presence-sweeper] %s cambió a online=%v pero no se resolvió su dueño o tenant; el evento no llegará a nadie", imei, online)
		return
	}

	hub.Broadcast <- &Message{
		TargetUsers: []string{owner.UserID},
		Payload:     payload,
		VehicleID:   owner.VehicleID,
		TenantID:    owner.TenantID,
	}
}
