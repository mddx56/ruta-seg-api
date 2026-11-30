package entities

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	GeofenceShapeCircle  = "CIRCLE"
	GeofenceShapePolygon = "POLYGON"
)

// Geofence es una zona reutilizable. La geometría vive en PostGIS (center/boundary, geography 4326)
// y se maneja con SQL en el repositorio; GORM solo conoce los campos escalares.
type Geofence struct {
	ID          uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	TenantID    uuid.UUID `gorm:"type:uuid;not null;index" json:"-"`
	Name        string    `gorm:"type:varchar(120);not null" json:"name"`
	Description *string   `gorm:"type:text" json:"description,omitempty"`
	Color       *string   `gorm:"type:varchar(9)" json:"color,omitempty"`

	Type string `gorm:"type:varchar(20);not null" json:"type"`
	// Radius en metros; solo para CIRCLE.
	Radius *float64 `gorm:"type:decimal(10,2)" json:"radius,omitempty"`
	// Version aumenta cada vez que cambia la forma, para invalidar el estado de las reglas que la usan.
	Version int `gorm:"not null;default:1" json:"version"`

	// Points es de solo lectura: lo deriva la vista geofence_points desde PostGIS.
	Points []GeofencePoint `gorm:"foreignKey:GeofenceID;-:migration" json:"points"`

	CreatedByID uuid.UUID `gorm:"type:uuid;not null" json:"created_by_id"`
	User        *User     `gorm:"foreignKey:CreatedByID" json:"user,omitempty"`
	Timestamp
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (g *Geofence) BeforeCreate(tx *gorm.DB) (err error) {
	if g.ID == uuid.Nil {
		g.ID = uuid.New()
	}
	return
}

// GeofencePoint es una fila de la vista geofence_points (no es una tabla): círculo = su centro,
// polígono = los vértices del anillo exterior sin repetir el de cierre.
type GeofencePoint struct {
	ID         uuid.UUID `json:"id"`
	GeofenceID uuid.UUID `json:"geofence_id"`
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	Sequence   int       `json:"sequence"`
}

func (GeofencePoint) TableName() string {
	return "geofence_points"
}
