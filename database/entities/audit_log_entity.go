package entities

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AuditAction string

const (
	AuditActionCreate       AuditAction = "create"
	AuditActionUpdate       AuditAction = "update"
	AuditActionDelete       AuditAction = "delete"
	AuditActionPhotoAdd     AuditAction = "photo_add"
	AuditActionPhotoDelete  AuditAction = "photo_delete"
	AuditActionPhotoPrimary AuditAction = "photo_primary"
)

// AuditChange guarda cómo era y cómo quedó lo que cambió.
type AuditChange struct {
	Before map[string]any `json:"before,omitempty"`
	After  map[string]any `json:"after,omitempty"`
}

// Value devuelve string y no []byte para que Postgres lo reciba como texto JSON.
func (c AuditChange) Value() (driver.Value, error) {
	encoded, err := json.Marshal(c)
	return string(encoded), err
}

func (c *AuditChange) Scan(value any) error {
	return scanJSON(value, c)
}

// AuditLog registra quién cambió qué. Solo se inserta: nunca se edita ni se borra.
type AuditLog struct {
	ID        uuid.UUID   `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	TenantID  *uuid.UUID  `gorm:"type:uuid;index" json:"tenant_id,omitempty"`
	ActorID   *uuid.UUID  `gorm:"type:uuid;index" json:"actor_id,omitempty"`
	ActorRole string      `gorm:"type:text" json:"actor_role"`
	Entity    string      `gorm:"type:text;not null;index:idx_audit_entity" json:"entity"`
	EntityID  string      `gorm:"type:text;not null;index:idx_audit_entity" json:"entity_id"`
	Action    AuditAction `gorm:"type:text;not null" json:"action"`
	Change    AuditChange `gorm:"type:jsonb" json:"change"`
	IP        string      `gorm:"type:text" json:"ip,omitempty"`
	CreatedAt time.Time   `gorm:"type:timestamp with time zone;index" json:"created_at"`
}

func (AuditLog) TableName() string { return "audit_logs" }
