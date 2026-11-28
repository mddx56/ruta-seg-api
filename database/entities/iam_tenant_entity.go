package entities

import (
	"time"

	"github.com/google/uuid"
)

// Las tres tablas siguientes solo guardan lo que un tenant tiene apagado o ajustado:
// una fila ausente significa habilitado, igual que el resto de TenantSettings.

// IamTenantClient habilita o apaga un cliente (web, mobile) para un tenant.
type IamTenantClient struct {
	TenantID   uuid.UUID  `gorm:"type:uuid;primaryKey" json:"tenant_id"`
	ClientCode string     `gorm:"type:varchar(20);primaryKey" json:"client_code"`
	Client     *IamClient `gorm:"foreignKey:ClientCode;references:Code" json:"-"`
	Enabled    bool       `gorm:"not null" json:"enabled"`
	CreatedAt  time.Time  `gorm:"type:timestamp with time zone" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"type:timestamp with time zone" json:"updated_at"`
}

func (IamTenantClient) TableName() string {
	return "iam.tenant_clients"
}

// IamTenantModule habilita o apaga un módulo completo para un tenant.
type IamTenantModule struct {
	TenantID   uuid.UUID  `gorm:"type:uuid;primaryKey" json:"tenant_id"`
	ModuleCode string     `gorm:"type:varchar(50);primaryKey" json:"module_code"`
	Module     *IamModule `gorm:"foreignKey:ModuleCode;references:Code" json:"-"`
	Enabled    bool       `gorm:"not null" json:"enabled"`
	CreatedAt  time.Time  `gorm:"type:timestamp with time zone" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"type:timestamp with time zone" json:"updated_at"`
}

func (IamTenantModule) TableName() string {
	return "iam.tenant_modules"
}

// IamTenantInterface apaga una interfaz suelta dentro de un módulo habilitado.
type IamTenantInterface struct {
	TenantID      uuid.UUID     `gorm:"type:uuid;primaryKey" json:"tenant_id"`
	InterfaceCode string        `gorm:"type:varchar(120);primaryKey" json:"interface_code"`
	Interface     *IamInterface `gorm:"foreignKey:InterfaceCode;references:Code" json:"-"`
	Enabled       bool          `gorm:"not null" json:"enabled"`
	CreatedAt     time.Time     `gorm:"type:timestamp with time zone" json:"created_at"`
	UpdatedAt     time.Time     `gorm:"type:timestamp with time zone" json:"updated_at"`
}

func (IamTenantInterface) TableName() string {
	return "iam.tenant_interfaces"
}
