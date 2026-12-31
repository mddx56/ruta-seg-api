package websocket

import (
	"context"
	"encoding/json"
	"log"
	"maps"
	"slices"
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

// deviceStatus es lo que el barrido compara para saber si debe avisar un cambio.
type deviceStatus struct {
	category      string
	ignitionKnown bool
	ignitionOn    bool
}

func statusOf(data DevicePositionData) deviceStatus {
	return deviceStatus{
		category:      data.Category,
		ignitionKnown: data.Ignition != nil,
		ignitionOn:    data.Ignition != nil && *data.Ignition,
	}
}

// StartPresenceSweeper recalcula cada 5 s el estado de cada IMEI y publica DEVICE_UPDATED cuando
// cambia la categoría o el encendido. El primer barrido compara contra el último evento guardado,
// así que tras reiniciar la API o Redis deja todo correcto.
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
	knownStatus := make(map[string]deviceStatus)

	go func() {
		ticker := time.NewTicker(presenceSweepInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !holdsSweeperLock(ctx, redisSvc, instanceID) {
					clear(knownStatus)
					continue
				}
				sweepPresence(ctx, presence, liveness, lookupOwner, hub, config, knownStatus)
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
	knownStatus map[string]deviceStatus,
) {
	// Se sella antes de leer: un evento en vivo posterior debe ganarle a este barrido.
	now := time.Now()
	lastSeenByIMEI, err := presence.All(ctx)
	if err != nil {
		log.Printf("[presence-sweeper] error leyendo last_seen: %v", err)
		return
	}
	imeis := slices.Collect(maps.Keys(lastSeenByIMEI))

	ignitions, err := presence.Ignitions(ctx, imeis)
	if err != nil {
		log.Printf("[presence-sweeper] error leyendo el encendido: %v", err)
		return
	}
	payloads, err := liveness.LastEventPayloads(ctx, imeis)
	if err != nil {
		log.Printf("[presence-sweeper] error leyendo los últimos eventos: %v", err)
		return
	}

	for imei, payload := range payloads {
		var event DevicePositionEvent
		if err := json.Unmarshal(payload, &event); err != nil {
			log.Printf("[presence-sweeper] snapshot inválido para %s: %v", imei, err)
			continue
		}

		previous, seen := knownStatus[imei]
		if !seen {
			previous = statusOf(event.Data)
		}
		if ignition, ok := ignitions[imei]; ok {
			event.Data.Ignition = &ignition
		}
		event.Data.applyState(config, now, lastSeenByIMEI[imei])

		current := statusOf(event.Data)
		knownStatus[imei] = current
		if current != previous {
			publishStateChange(ctx, lookupOwner, hub, event)
		}
	}
}

func publishStateChange(ctx context.Context, lookupOwner DeviceOwnerLookup, hub *Hub, event DevicePositionEvent) {
	imei := event.Data.IMEI
	owner, found := lookupOwner(ctx, imei)
	if !found || owner.TenantID == "" {
		log.Printf("[presence-sweeper] %s cambió a %s pero no se resolvió su dueño o tenant; el evento no llegará a nadie", imei, event.Data.Category)
		return
	}

	payload, err := json.Marshal(event)
	if err != nil {
		log.Printf("[presence-sweeper] error serializando evento de %s: %v", imei, err)
		return
	}

	hub.Broadcast <- &Message{
		TargetUsers: []string{owner.UserID},
		Payload:     payload,
		VehicleID:   owner.VehicleID,
		TenantID:    owner.TenantID,
	}
}
