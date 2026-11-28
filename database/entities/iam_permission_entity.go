package entities

import "time"

// IamPermission es una acción concreta de una interfaz (por ejemplo web.fleet.vehicles.export).
type IamPermission struct {
	Code string `gorm:"primaryKey;type:varchar(160)" json:"code"`

	InterfaceCode string        `gorm:"type:varchar(120);not null;index" json:"interface_code"`
	Interface     *IamInterface `gorm:"foreignKey:InterfaceCode;references:Code" json:"interface,omitempty"`

	Action string `gorm:"type:varchar(40);not null" json:"action"`
	Label  string `gorm:"type:varchar(100);not null" json:"label"`

	// DeprecatedAt marca un permiso que ningún módulo declara ya; no se borra para conservar la auditoría.
	DeprecatedAt *time.Time `gorm:"type:timestamp with time zone" json:"deprecated_at,omitempty"`

	Timestamp
}

func (IamPermission) TableName() string {
	return "iam.permissions"
}
