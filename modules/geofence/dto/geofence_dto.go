package dto

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	MESSAGE_SUCCESS               = "Éxito"
	MESSAGE_CREATED               = "Creado exitosamente"
	MESSAGE_UPDATED               = "Actualizado exitosamente"
	MESSAGE_DELETED               = "Eliminado exitosamente"
	MESSAGE_FAILED_BAD_REQUEST    = "Petición incorrecta"
	MESSAGE_FAILED_INVALID_ID     = "ID inválido"
	MESSAGE_FAILED_NOT_FOUND      = "Geocerca no encontrada"
	MESSAGE_FAILED_CONFLICT       = "Conflicto"
	MESSAGE_INTERNAL_SERVER_ERROR = "Error interno del servidor"
)

const (
	MaxRadiusMeters        = 50000.0
	MaxPolygonVertices     = 500
	MinPolygonVertices     = 3
	MaxPolygonAreaSquareKm = 1000.0
	MaxNameLength          = 120
	ColorPattern           = `^#[0-9A-Fa-f]{6}([0-9A-Fa-f]{2})?$`
)

var (
	ErrInvalidGeofence = errors.New("geocerca inválida")
	ErrNotFound        = errors.New("geocerca no encontrada")
	ErrNameTaken       = errors.New("ya existe una geocerca con ese nombre")
	ErrInUse           = errors.New("la geocerca está en uso")
)

type GeofencePointRequest struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Sequence  int     `json:"sequence"`
}

type GeofenceCreateRequest struct {
	Name        string                 `json:"name" binding:"required,max=120"`
	Description *string                `json:"description,omitempty"`
	Color       *string                `json:"color,omitempty"`
	Type        string                 `json:"type" binding:"required,oneof=CIRCLE POLYGON"`
	Radius      *float64               `json:"radius,omitempty"`
	Points      []GeofencePointRequest `json:"points" binding:"required,min=1,max=500,dive"`
}

type GeofenceUpdateRequest struct {
	ID          uuid.UUID              `json:"id" binding:"-"`
	Name        string                 `json:"name" binding:"omitempty,max=120"`
	Description *string                `json:"description,omitempty"`
	Color       *string                `json:"color,omitempty"`
	Type        string                 `json:"type" binding:"omitempty,oneof=CIRCLE POLYGON"`
	Radius      *float64               `json:"radius,omitempty"`
	Points      []GeofencePointRequest `json:"points,omitempty" binding:"omitempty,max=500,dive"`
}

type GeofencePointResponse struct {
	ID        uuid.UUID `json:"id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Sequence  int       `json:"sequence"`
}

type GeofenceResponse struct {
	ID          uuid.UUID               `json:"id"`
	Name        string                  `json:"name"`
	Description *string                 `json:"description,omitempty"`
	Color       *string                 `json:"color,omitempty"`
	Type        string                  `json:"type"`
	Radius      *float64                `json:"radius,omitempty"`
	Version     int                     `json:"version"`
	Points      []GeofencePointResponse `json:"points"`
	Geometry    json.RawMessage         `json:"geometry,omitempty"`
	CreatedByID uuid.UUID               `json:"created_by_id"`
	CreatedAt   time.Time               `json:"created_at"`
	Status      bool                    `json:"status"`
}

type GeofenceUsage struct {
	Routes int64 `json:"routes"`
	Rules  int64 `json:"rules"`
}
