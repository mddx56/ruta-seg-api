package dto

import "github.com/google/uuid"

const (
	MESSAGE_SUCCESS            = "Éxito"
	MESSAGE_CREATED            = "Creado exitosamente"
	MESSAGE_UPDATED            = "Actualizado exitosamente"
	MESSAGE_DELETED            = "Eliminado exitosamente"
	MESSAGE_FAILED_BAD_REQUEST = "Revisa los datos ingresados"
	MESSAGE_FAILED_INVALID_ID  = "El identificador enviado no es válido."
)

type ColorCreateRequest struct {
	Name string  `json:"name" binding:"required"`
	Hex  *string `json:"hex" binding:"omitzero,max=9"`
}

type ColorUpdateRequest struct {
	ID   uuid.UUID `json:"id" binding:"required"`
	Name string    `json:"name" binding:"omitempty"`
	Hex  *string   `json:"hex" binding:"omitzero,max=9"`
}

type ModelColorsRequest struct {
	ColorIDs []uuid.UUID `json:"color_ids" binding:"required"`
}

type ColorResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Hex  *string   `json:"hex,omitempty"`
}

// ModelColorsResponse: Restricted es true cuando el modelo tiene sus colores cargados;
// si es false, Colors trae el catálogo completo porque aún no hay datos del modelo.
type ModelColorsResponse struct {
	Restricted bool            `json:"restricted"`
	Colors     []ColorResponse `json:"colors"`
}
