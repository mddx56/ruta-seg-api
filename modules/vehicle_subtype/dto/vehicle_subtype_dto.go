package dto

import "github.com/google/uuid"

const (
	MESSAGE_SUCCESS            = "Éxito"
	MESSAGE_CREATED            = "Creado exitosamente"
	MESSAGE_UPDATED            = "Actualizado exitosamente"
	MESSAGE_DELETED            = "Eliminado exitosamente"
	MESSAGE_FAILED_INVALID_ID  = "El identificador enviado no es válido."
	MESSAGE_FAILED_BAD_REQUEST = "Revisa los datos ingresados"
)

type VehicleSubtypeCreateRequest struct {
	Name          string    `json:"name" binding:"required"`
	VehicleTypeID uuid.UUID `json:"vehicle_type_id" binding:"required"`
}

type VehicleSubtypeUpdateRequest struct {
	ID            uuid.UUID `json:"id" binding:"required"`
	Name          string    `json:"name" binding:"omitempty"`
	VehicleTypeID uuid.UUID `json:"vehicle_type_id" binding:"omitempty"`
}

type VehicleSubtypeResponse struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	VehicleTypeID uuid.UUID `json:"vehicle_type_id"`
}
