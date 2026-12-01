package dto

import (
	"errors"

	"github.com/google/uuid"
)

const (
	MESSAGE_SUCCESS               = "Éxito"
	MESSAGE_CREATED               = "Creado exitosamente"
	MESSAGE_UPDATED               = "Actualizado exitosamente"
	MESSAGE_DELETED               = "Eliminado exitosamente"
	MESSAGE_FAILED_BAD_REQUEST    = "Petición incorrecta"
	MESSAGE_FAILED_INVALID_ID     = "ID inválido"
	MESSAGE_INTERNAL_SERVER_ERROR = "Error interno del servidor"
)

var (
	ErrInvalidIcon  = errors.New("el icono solo admite letras, números, guion y guion bajo (máximo 64 caracteres)")
	ErrInvalidColor = errors.New("el color debe tener el formato #RRGGBB")
)

type VehicleTypeCreateRequest struct {
	TypeName   string  `json:"name" binding:"required"`
	Code       *string `json:"code" binding:"omitempty,max=8"`
	IconWeb    *string `json:"icon_web" binding:"omitempty,max=64"`
	IconMobile *string `json:"icon_mobile" binding:"omitempty,max=64"`
	Color      *string `json:"color" binding:"omitempty,max=7"`
}

// En la actualización, un campo ausente no cambia; un icono vacío lo quita.
type VehicleTypeUpdateRequest struct {
	ID         uuid.UUID `json:"id" binding:"required"`
	TypeName   string    `json:"name" binding:"omitempty"`
	Code       *string   `json:"code" binding:"omitempty,max=8"`
	IconWeb    *string   `json:"icon_web" binding:"omitempty,max=64"`
	IconMobile *string   `json:"icon_mobile" binding:"omitempty,max=64"`
	Color      *string   `json:"color" binding:"omitempty,max=7"`
}

type VehicleTypeResponse struct {
	ID         uuid.UUID `json:"id"`
	TypeName   string    `json:"name"`
	Code       *string   `json:"code,omitempty"`
	IconWeb    *string   `json:"icon_web,omitempty"`
	IconMobile *string   `json:"icon_mobile,omitempty"`
	Color      string    `json:"color"`
}
