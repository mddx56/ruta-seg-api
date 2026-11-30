package service

import (
	"context"
	"log"
	"time"

	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
)

// RedisCache adapta Redis a Cache; un fallo de Redis nunca rompe la consulta.
type RedisCache struct {
	redis redisProvider.RedisService
}

func NewRedisCache(redis redisProvider.RedisService) *RedisCache {
	return &RedisCache{redis: redis}
}

func (c *RedisCache) Get(ctx context.Context, key string) (string, bool) {
	value, err := c.redis.Get(ctx, key)
	return value, err == nil && value != ""
}

func (c *RedisCache) Set(ctx context.Context, key, value string, ttl time.Duration) {
	if err := c.redis.Set(ctx, key, value, ttl); err != nil {
		log.Printf("[maps] no se pudo guardar en caché %s: %v", key, err)
	}
}

// MemoryCache es la caché sin Redis, para pruebas.
type MemoryCache struct {
	values map[string]string
}

func NewMemoryCache() *MemoryCache { return &MemoryCache{values: map[string]string{}} }

func (c *MemoryCache) Get(_ context.Context, key string) (string, bool) {
	value, ok := c.values[key]
	return value, ok
}

func (c *MemoryCache) Set(_ context.Context, key, value string, _ time.Duration) {
	c.values[key] = value
}
