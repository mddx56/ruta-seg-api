// Package cache guarda en Redis el catálogo de tipos de vehículo, que se lee constantemente y casi no cambia.
package cache

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_type/dto"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"golang.org/x/sync/singleflight"
)

const (
	// CatalogKey es global: el catálogo de tipos es compartido por todos los tenants.
	CatalogKey = "catalog:vehicle-types:v1"
	// CatalogTTL acota cuánto puede durar un dato viejo si falla el borrado en Redis.
	CatalogTTL = time.Hour
)

// Store es el almacén de texto con vencimiento; si falla, el catálogo se lee de la base.
type Store interface {
	Get(ctx context.Context, key string) (string, bool)
	Set(ctx context.Context, key, value string, ttl time.Duration)
	Delete(ctx context.Context, key string) error
}

// Catalog sirve la lista de tipos desde la caché y la reconstruye con `load` cuando falta.
type Catalog struct {
	store Store
	group singleflight.Group
}

func NewCatalog(store Store) *Catalog {
	return &Catalog{store: store}
}

// List devuelve la lista cacheada. Varias lecturas simultáneas con la caché vacía comparten una sola consulta a la base.
func (c *Catalog) List(ctx context.Context, load func(context.Context) ([]dto.VehicleTypeResponse, error)) ([]dto.VehicleTypeResponse, error) {
	if c == nil || c.store == nil {
		return load(ctx)
	}
	if raw, ok := c.store.Get(ctx, CatalogKey); ok {
		var items []dto.VehicleTypeResponse
		if json.Unmarshal([]byte(raw), &items) == nil {
			return items, nil
		}
	}

	value, err, _ := c.group.Do(CatalogKey, func() (any, error) {
		// Sin la cancelación del primer solicitante: si abandona, los demás igual necesitan el resultado.
		loadCtx := context.WithoutCancel(ctx)
		items, err := load(loadCtx)
		if err != nil {
			return nil, err
		}
		if encoded, marshalErr := json.Marshal(items); marshalErr == nil {
			c.store.Set(loadCtx, CatalogKey, string(encoded), CatalogTTL)
		}
		return items, nil
	})
	if err != nil {
		return nil, err
	}
	return value.([]dto.VehicleTypeResponse), nil
}

// Invalidate se llama después de guardar un cambio en la base; la siguiente lectura reconstruye la lista.
func (c *Catalog) Invalidate(ctx context.Context) {
	if c == nil || c.store == nil {
		return
	}
	if err := c.store.Delete(ctx, CatalogKey); err != nil {
		log.Printf("[vehicle-types] no se pudo invalidar la caché (vence sola en %s): %v", CatalogTTL, err)
	}
}

// RedisStore adapta Redis a Store.
type RedisStore struct {
	redis redisProvider.RedisService
}

func NewRedisStore(redis redisProvider.RedisService) *RedisStore {
	return &RedisStore{redis: redis}
}

func (s *RedisStore) Get(ctx context.Context, key string) (string, bool) {
	value, err := s.redis.Get(ctx, key)
	return value, err == nil && value != ""
}

func (s *RedisStore) Set(ctx context.Context, key, value string, ttl time.Duration) {
	if err := s.redis.Set(ctx, key, value, ttl); err != nil {
		log.Printf("[vehicle-types] no se pudo guardar en caché: %v", err)
	}
}

func (s *RedisStore) Delete(ctx context.Context, key string) error {
	return s.redis.Delete(ctx, key)
}

// MemoryStore es el almacén sin Redis, para pruebas.
type MemoryStore struct {
	mutex  sync.Mutex
	values map[string]string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{values: map[string]string{}}
}

func (s *MemoryStore) Get(_ context.Context, key string) (string, bool) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	value, ok := s.values[key]
	return value, ok
}

func (s *MemoryStore) Set(_ context.Context, key, value string, _ time.Duration) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.values[key] = value
}

func (s *MemoryStore) Delete(_ context.Context, key string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	delete(s.values, key)
	return nil
}
