package entities

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VehicleSubtype clasifica un tipo de vehículo (ej. moto: scooter, naked, trabajo).
type VehicleSubtype struct {
	ID            uuid.UUID    `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	Name          string       `gorm:"type:text;not null;uniqueIndex:idx_vehicle_subtype_type_name" json:"name"`
	VehicleTypeID uuid.UUID    `gorm:"type:uuid;not null;uniqueIndex:idx_vehicle_subtype_type_name" json:"vehicle_type_id"`
	VehicleType   *VehicleType `gorm:"foreignKey:VehicleTypeID" json:"vehicle_type,omitempty"`

	Timestamp
}

func (vs *VehicleSubtype) BeforeCreate(tx *gorm.DB) (err error) {
	if vs.ID == uuid.Nil {
		vs.ID = uuid.New()
	}
	return
}
