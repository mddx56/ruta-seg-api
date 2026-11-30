package dto

const (
	MESSAGE_SUCCESS            = "Éxito"
	MESSAGE_UPDATED            = "Foto de perfil actualizada"
	MESSAGE_DELETED            = "Foto de perfil eliminada"
	MESSAGE_FAILED_BAD_REQUEST = "Revisa los datos ingresados"
)

type UploadURLRequest struct {
	ContentType string `json:"content_type" binding:"required"`
	Size        int64  `json:"size" binding:"required,min=1"`
}

type UploadURLResponse struct {
	UploadURL string `json:"upload_url"`
	Key       string `json:"key"`
}

type SavePhotoRequest struct {
	Key string `json:"key" binding:"required"`
}

type PhotoResponse struct {
	ImageURL string `json:"image_url"`
}
