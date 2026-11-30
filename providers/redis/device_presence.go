package redis

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// DeviceLastSeenKey es el ZSET que escribe motos-socket con cada trama de un IMEI con tenant
// conocido. Score = unix en segundos del reloj del servidor.
const DeviceLastSeenKey = "device:last_seen"

type DevicePresence interface {
	LastSeen(ctx context.Context, imeis []string) map[string]time.Time
	All(ctx context.Context) (map[string]time.Time, error)
}

type devicePresence struct {
	redis RedisService
}

func NewDevicePresence(redis RedisService) DevicePresence {
	return &devicePresence{redis: redis}
}

func (p *devicePresence) LastSeen(ctx context.Context, imeis []string) map[string]time.Time {
	result := make(map[string]time.Time, len(imeis))
	if len(imeis) == 0 {
		return result
	}

	scores, err := p.redis.Client().ZMScore(ctx, DeviceLastSeenKey, imeis...).Result()
	if err != nil {
		return result
	}
	for index, score := range scores {
		if score > 0 {
			result[imeis[index]] = time.Unix(int64(score), 0)
		}
	}
	return result
}

func (p *devicePresence) All(ctx context.Context) (map[string]time.Time, error) {
	members, err := p.redis.Client().ZRangeWithScores(ctx, DeviceLastSeenKey, 0, -1).Result()
	if err != nil && err != goredis.Nil {
		return nil, err
	}
	result := make(map[string]time.Time, len(members))
	for _, member := range members {
		if imei, ok := member.Member.(string); ok {
			result[imei] = time.Unix(int64(member.Score), 0)
		}
	}
	return result, nil
}
