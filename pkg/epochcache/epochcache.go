// Package epochcache guarda valores JSON en Redis atados a una "época": subir la época invalida de golpe todo lo guardado
// antes, sin tener que listar ni borrar claves. Si Redis falla, las lecturas fallan abiertas (el llamador recalcula).
package epochcache

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const (
	redisTimeout = 300 * time.Millisecond
	recheckDelay = 3 * time.Second
)

type Cache struct {
	client   *redis.Client
	epochKey string
}

func New(client *redis.Client, epochKey string) *Cache {
	return &Cache{client: client, epochKey: epochKey}
}

type entry struct {
	Epoch int64           `json:"e"`
	Data  json.RawMessage `json:"d"`
}

// Get devuelve el valor guardado si su época sigue vigente. epoch es la época leída, para pasarla a Set.
func (c *Cache) Get(ctx context.Context, key string, dest any) (hit bool, epoch int64, err error) {
	if c == nil || c.client == nil {
		return false, 0, redis.ErrClosed
	}
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()

	pipe := c.client.Pipeline()
	epochCmd := pipe.Get(ctx, c.epochKey)
	valueCmd := pipe.Get(ctx, key)
	if _, execErr := pipe.Exec(ctx); execErr != nil && execErr != redis.Nil {
		return false, 0, execErr
	}

	epoch, _ = epochCmd.Int64()
	raw, getErr := valueCmd.Result()
	if getErr != nil {
		return false, epoch, nil
	}
	var stored entry
	if json.Unmarshal([]byte(raw), &stored) != nil || stored.Epoch != epoch {
		return false, epoch, nil
	}
	if json.Unmarshal(stored.Data, dest) != nil {
		return false, epoch, nil
	}
	return true, epoch, nil
}

func (c *Cache) Set(ctx context.Context, key string, epoch int64, value any, ttl time.Duration) {
	if c == nil || c.client == nil {
		return
	}
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	payload, err := json.Marshal(entry{Epoch: epoch, Data: data})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	c.client.Set(ctx, key, payload, ttl)
}

// Bump sube la época: lo guardado antes deja de valer.
func (c *Cache) Bump(ctx context.Context) {
	if c == nil || c.client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), redisTimeout)
	defer cancel()
	c.client.Incr(ctx, c.epochKey)
}

// RegisterWrites sube la época cuando una escritura cumple matches. Lo hace al instante y otra vez unos segundos después:
// el callback corre antes del commit y un request intermedio podría recachear datos viejos.
func (c *Cache) RegisterWrites(db *gorm.DB, name string, matches func(table, sql string) bool) error {
	hook := func(tx *gorm.DB) {
		if tx.Error != nil || tx.Statement == nil {
			return
		}
		table := tx.Statement.Table
		if table == "" && tx.Statement.Schema != nil {
			table = tx.Statement.Schema.Table
		}
		sql := tx.Statement.SQL.String()
		if !IsWrite(sql) || !matches(table, sql) {
			return
		}
		c.Bump(tx.Statement.Context)
		time.AfterFunc(recheckDelay, func() { c.Bump(context.Background()) })
	}
	callbacks := db.Callback()
	if err := callbacks.Create().After("gorm:create").Register(name+":create", hook); err != nil {
		return err
	}
	if err := callbacks.Update().After("gorm:update").Register(name+":update", hook); err != nil {
		return err
	}
	if err := callbacks.Delete().After("gorm:delete").Register(name+":delete", hook); err != nil {
		return err
	}
	return callbacks.Raw().After("gorm:raw").Register(name+":raw", hook)
}

func IsWrite(sql string) bool {
	head := strings.ToUpper(strings.TrimSpace(sql))
	return strings.HasPrefix(head, "INSERT") || strings.HasPrefix(head, "UPDATE") || strings.HasPrefix(head, "DELETE")
}

// SetClause devuelve el SQL de un UPDATE sin su WHERE: solo lo que se asigna.
func SetClause(sql string) string {
	if cut := strings.Index(strings.ToUpper(sql), " WHERE "); cut >= 0 {
		return sql[:cut]
	}
	return sql
}
