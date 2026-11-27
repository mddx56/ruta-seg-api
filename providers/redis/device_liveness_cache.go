package redis

import (
	"context"
	"strings"
	"time"
)

const (
	deviceLivenessKeyPrefix = "device:online:"
	deviceSnapshotKeyPrefix = "device:snapshot:"

	// DeviceOfflineThreshold es cuánto tiempo sin reportar posición hace que un
	// dispositivo se considere offline en tiempo real.
	DeviceOfflineThreshold = 30 * time.Second
	// deviceSnapshotTTL solo evita que queden claves huérfanas de dispositivos
	// dados de baja; el snapshot se sobreescribe en cada posición mientras el
	// dispositivo siga activo.
	deviceSnapshotTTL = 24 * time.Hour
)

// DeviceLivenessCache marca, con un TTL, la última vez que un IMEI reportó
// posición y guarda el último payload DEVICE_UPDATED enviado. Cuando la clave
// de TTL expira sin haberse renovado, Redis emite una keyspace notification
// que el offline watcher usa para reenviar ese mismo payload con
// category "offline" (ver providers/websocket/offline_watcher.go), sin
// necesidad de barrer la flota completa cada N segundos.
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

func deviceLivenessKey(imei string) string { return deviceLivenessKeyPrefix + imei }
func deviceSnapshotKey(imei string) string { return deviceSnapshotKeyPrefix + imei }

func (c *deviceLivenessCache) Touch(ctx context.Context, imei string, lastEventPayload []byte) error {
	if err := c.redis.Set(ctx, deviceLivenessKey(imei), "1", DeviceOfflineThreshold); err != nil {
		return err
	}
	return c.redis.Set(ctx, deviceSnapshotKey(imei), string(lastEventPayload), deviceSnapshotTTL)
}

func (c *deviceLivenessCache) GetLastEventPayload(ctx context.Context, imei string) ([]byte, bool) {
	val, err := c.redis.Get(ctx, deviceSnapshotKey(imei))
	if err != nil {
		return nil, false
	}
	return []byte(val), true
}

// LivenessIMEIFromKey extrae el IMEI de una clave expirada de Redis
// ("device:online:<imei>"). ok=false si la clave no corresponde a este prefijo.
func LivenessIMEIFromKey(key string) (string, bool) {
	imei, found := strings.CutPrefix(key, deviceLivenessKeyPrefix)
	return imei, found
}
