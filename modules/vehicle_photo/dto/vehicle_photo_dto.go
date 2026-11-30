package dto

import (
	"time"

	"github.com/google/uuid"
)

const (
	MESSAGE_SUCCESS            = "Éxito"
	MESSAGE_CREATED            = "Foto agregada"
	MESSAGE_UPDATED            = "Foto actualizada"
	MESSAGE_DELETED            = "Foto eliminada"
	MESSAGE_FAILED_BAD_REQUEST = "Revisa los datos ingresados"
)

type UploadURLRequest struct {
	ContentType string `json:"content_type" binding:"required"`
	Size        int64  `json:"size" binding:"required,min=1"`
	ThumbSize   int64  `json:"thumb_size" binding:"required,min=1"`
}

type SignedUpload struct {
	UploadURL string `json:"upload_url"`
	Key       string `json:"key"`
}

type UploadURLResponse struct {
	Photo SignedUpload `json:"photo"`
	Thumb SignedUpload `json:"thumb"`
}

type RegisterPhotoRequest struct {
	Key      string `json:"key" binding:"required"`
	ThumbKey string `json:"thumb_key" binding:"required"`
}

type PhotoResponse struct {
	ID        uuid.UUID `json:"id"`
	URL       string    `json:"url"`
	ThumbURL  string    `json:"thumb_url"`
	IsPrimary bool      `json:"is_primary"`
	CreatedAt time.Time `json:"created_at"`
}
