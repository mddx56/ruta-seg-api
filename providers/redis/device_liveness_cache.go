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
	deviceSnapshotTTL = 24 * time.Hour
)

// DeviceLivenessCache guarda el último payload DEVICE_UPDATED enviado de cada IMEI, para que el
// barrido de presencia (providers/websocket/presence_sweeper.go) lo reenvíe con el estado nuevo.
type DeviceLivenessCache interface {
	Touch(ctx context.Context, imei string, lastEventPayload []byte) error
	GetLastEventPayload(ctx context.Context, imei string) ([]byte, bool)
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

func (c *deviceLivenessCache) GetLastEventPayload(ctx context.Context, imei string) ([]byte, bool) {
	val, err := c.redis.Get(ctx, deviceSnapshotKey(imei))
	if err != nil {
		return nil, false
	}
	return []byte(val), true
}
