package entities

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VehiclePhoto es una foto de un vehículo guardada en el almacenamiento de objetos (R2).
// Key y ThumbKey son las llaves del objeto; la URL pública se arma con la base configurada.
type VehiclePhoto struct {
	ID        uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	TenantID  uuid.UUID `gorm:"type:uuid;not null;index" json:"-"`
	VehicleID uuid.UUID `gorm:"type:uuid;not null;index" json:"vehicle_id"`
	Key       string    `gorm:"type:text;not null" json:"key"`
	ThumbKey  string    `gorm:"type:text;not null" json:"thumb_key"`
	IsPrimary bool      `gorm:"default:false" json:"is_primary"`

	CreatedByID *uuid.UUID `gorm:"type:uuid" json:"created_by_id,omitempty"`

	Timestamp
}

func (p *VehiclePhoto) BeforeCreate(tx *gorm.DB) (err error) {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return
}
