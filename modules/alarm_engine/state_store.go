package alarmengine

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/google/uuid"
)

const (
	stateKeyPrefix = "alarmrule:"
	stateTTL       = 14 * 24 * time.Hour
)

func stateKey(ruleID uuid.UUID, imei string) string {
	return stateKeyPrefix + ruleID.String() + ":" + imei
}

// RedisStateStore conserva el estado entre posiciones y reinicios; si Redis falla, el estado se
// trata como vacío (a lo sumo se pierde una confirmación, nunca se bloquea la evaluación).
type RedisStateStore struct {
	redis redisProvider.RedisService
}

func NewRedisStateStore(redis redisProvider.RedisService) *RedisStateStore {
	return &RedisStateStore{redis: redis}
}

func (s *RedisStateStore) Load(ctx context.Context, ruleID uuid.UUID, imei string) State {
	raw, err := s.redis.Get(ctx, stateKey(ruleID, imei))
	if err != nil {
		return State{}
	}
	var state State
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		log.Printf("[alarm-engine] estado inválido de la regla %s para %s, se descarta: %v", ruleID, imei, err)
		return State{}
	}
	return state
}

func (s *RedisStateStore) Save(ctx context.Context, ruleID uuid.UUID, imei string, state State) {
	encoded, err := json.Marshal(state)
	if err != nil {
		return
	}
	if err := s.redis.Set(ctx, stateKey(ruleID, imei), encoded, stateTTL); err != nil {
		log.Printf("[alarm-engine] no se pudo guardar el estado de la regla %s para %s: %v", ruleID, imei, err)
	}
}

// MemoryStateStore es el almacén sin Redis, para pruebas y para entornos sin Redis.
type MemoryStateStore struct {
	mutex  sync.Mutex
	states map[string]State
}

func NewMemoryStateStore() *MemoryStateStore {
	return &MemoryStateStore{states: make(map[string]State)}
}

func (s *MemoryStateStore) Load(_ context.Context, ruleID uuid.UUID, imei string) State {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.states[stateKey(ruleID, imei)]
}

func (s *MemoryStateStore) Save(_ context.Context, ruleID uuid.UUID, imei string, state State) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.states[stateKey(ruleID, imei)] = state
}
