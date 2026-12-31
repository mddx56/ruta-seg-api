package redis

import (
	"context"
	"time"
)

const (
	deviceSnapshotKeyPrefix = "device:snapshot:"

	// deviceSnapshotTTL solo evita que queden claves huérfanas de dispositivos
	// dados de baja; el snapshot se sobreescribe en cada posición mientras el
	// dispositivo siga activo.
	deviceSnapshotTTL = 30 * 24 * time.Hour
)

// DeviceLivenessCache guarda el último payload DEVICE_UPDATED enviado de cada IMEI, para que el
// barrido de presencia (providers/websocket/presence_sweeper.go) lo reenvíe con el estado nuevo.
type DeviceLivenessCache interface {
	Touch(ctx context.Context, imei string, lastEventPayload []byte) error
	LastEventPayloads(ctx context.Context, imeis []string) (map[string][]byte, error)
}

type deviceLivenessCache struct {
	redis RedisService
}

func NewDeviceLivenessCache(redis RedisService) DeviceLivenessCache {
	return &deviceLivenessCache{redis: redis}
}

func deviceSnapshotKey(imei string) string { return deviceSnapshotKeyPrefix + imei }

func (c *deviceLivenessCache) Touch(ctx context.Context, imei string, lastEventPayload []byte) error {
	return c.redis.Set(ctx, deviceSnapshotKey(imei), string(lastEventPayload), deviceSnapshotTTL)
}

func (c *deviceLivenessCache) LastEventPayloads(ctx context.Context, imeis []string) (map[string][]byte, error) {
	result := make(map[string][]byte, len(imeis))
	if len(imeis) == 0 {
		return result, nil
	}

	keys := make([]string, len(imeis))
	for index, imei := range imeis {
		keys[index] = deviceSnapshotKey(imei)
	}
	values, err := c.redis.Client().MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	for index, value := range values {
		if payload, ok := value.(string); ok {
			result[imeis[index]] = []byte(payload)
		}
	}
	return result, nil
}
