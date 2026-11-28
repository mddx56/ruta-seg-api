package entities

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type IamAuditEntity string

const (
	IamAuditEntityRole            IamAuditEntity = "role"
	IamAuditEntityRolePermissions IamAuditEntity = "role_permissions"
	IamAuditEntityUserRole        IamAuditEntity = "user_role"
	IamAuditEntityTenantClients   IamAuditEntity = "tenant_clients"
	IamAuditEntityTenantModules   IamAuditEntity = "tenant_modules"
	IamAuditEntityTemplate        IamAuditEntity = "template"
	IamAuditEntityCatalog         IamAuditEntity = "catalog"
)

// IamAuditChange guarda cómo era y cómo quedó lo que cambió.
type IamAuditChange struct {
	Before map[string]any `json:"before,omitempty"`
	After  map[string]any `json:"after,omitempty"`
}

// Value devuelve string y no []byte por el mismo motivo que TenantSettings.
func (c IamAuditChange) Value() (driver.Value, error) {
	encoded, err := json.Marshal(c)
	return string(encoded), err
}

func (c *IamAuditChange) Scan(value any) error {
	return scanJSON(value, c)
}

// IamAuditLog registra cada cambio de roles, permisos y módulos. Solo se inserta: nunca se edita ni se borra.
type IamAuditLog struct {
	ID uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`

	// TenantID es nulo en los cambios de plataforma (catálogo, plantillas).
	TenantID    *uuid.UUID `gorm:"type:uuid;index" json:"tenant_id,omitempty"`
	ActorUserID uuid.UUID  `gorm:"type:uuid;not null;index" json:"actor_user_id"`

	// ActingAsPlatform marca al super_admin operando dentro de un tenant.
	ActingAsPlatform bool `gorm:"not null;default:false" json:"acting_as_platform"`

	Entity   IamAuditEntity `gorm:"type:varchar(40);not null;index" json:"entity"`
	EntityID string         `gorm:"type:varchar(160);not null" json:"entity_id"`
	Change   IamAuditChange `gorm:"type:jsonb;not null;default:'{}'" json:"change"`

	CreatedAt time.Time `gorm:"type:timestamp with time zone;index" json:"created_at"`
}

func (IamAuditLog) TableName() string {
	return "iam.audit_log"
}

func (l *IamAuditLog) BeforeCreate(_ *gorm.DB) (err error) {
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
	}
	return
}
