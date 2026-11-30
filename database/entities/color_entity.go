package entities

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Color es el catálogo global de colores de vehículo.
type Color struct {
	ID   uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	Name string    `gorm:"type:text;unique;not null" json:"name"`
	Hex  *string   `gorm:"type:varchar(9)" json:"hex,omitempty"`

	Timestamp
}

func (c *Color) BeforeCreate(tx *gorm.DB) (err error) {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return
}

// ModelColor indica en qué colores existe un modelo.
type ModelColor struct {
	ModelID uuid.UUID `gorm:"type:uuid;primaryKey" json:"model_id"`
	ColorID uuid.UUID `gorm:"type:uuid;primaryKey" json:"color_id"`
}
