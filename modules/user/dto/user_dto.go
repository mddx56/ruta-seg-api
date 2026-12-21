package dto

import (
	"errors"
	"mime/multipart"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	// Failed
	MESSAGE_FAILED_GET_DATA_FROM_BODY = "Revisa los datos ingresados"
	MESSAGE_FAILED_REGISTER_USER      = "No se pudo crear la cuenta"
	MESSAGE_FAILED_GET_LIST_USER      = "No se pudo cargar la lista de usuarios"
	MESSAGE_FAILED_TOKEN_NOT_VALID    = "El enlace no es válido"
	MESSAGE_FAILED_TOKEN_NOT_FOUND    = "No encontramos el enlace"
	MESSAGE_FAILED_GET_USER           = "No se pudo cargar el usuario"
	MESSAGE_FAILED_LOGIN              = "No se pudo iniciar sesión"
	MESSAGE_FAILED_UPDATE_USER        = "No se pudo actualizar el usuario"
	MESSAGE_FAILED_DELETE_USER        = "No se pudo eliminar el usuario"
	MESSAGE_FAILED_PROSES_REQUEST     = "No se pudo procesar la solicitud"
	MESSAGE_FAILED_DENIED_ACCESS      = "No tienes permiso para hacer esto"
	MESSAGE_FAILED_VERIFY_EMAIL       = "No se pudo verificar el correo"

	// Success
	MESSAGE_SUCCESS_REGISTER_USER           = "usuario creado correctamente"
	MESSAGE_SUCCESS_GET_LIST_USER           = "lista de usuarios obtenida correctamente"
	MESSAGE_SUCCESS_GET_USER                = "usuario obtenido correctamente"
	MESSAGE_SUCCESS_LOGIN                   = "sesion iniciada correctamente"
	MESSAGE_SUCCESS_UPDATE_USER             = "usuario actualizado correctamente"
	MESSAGE_SUCCESS_DELETE_USER             = "usuario eliminado correctamente"
	MESSAGE_SEND_VERIFICATION_EMAIL_SUCCESS = "verificacion de email enviada correctamente"
	MESSAGE_SUCCESS_VERIFY_EMAIL            = "email verificado correctamente"
)

var (
	ErrCreateUser             = errors.New("No pudimos crear la cuenta. Inténtalo de nuevo.")
	ErrGetUserById            = errors.New("No encontramos ese usuario.")
	ErrGetUserByEmail         = errors.New("No encontramos una cuenta con ese correo.")
	ErrEmailAlreadyExists     = errors.New("Ese correo ya está registrado. Inicia sesión o usa otro correo.")
	ErrUpdateUser             = errors.New("No pudimos guardar los cambios. Inténtalo de nuevo.")
	ErrUserNotFound           = errors.New("No encontramos ese usuario.")
	ErrEmailNotFound          = errors.New("No encontramos una cuenta con ese correo.")
	ErrDeleteUser             = errors.New("No pudimos eliminar el usuario. Inténtalo de nuevo.")
	ErrTokenInvalid           = errors.New("El enlace no es válido. Pide uno nuevo.")
	ErrTokenExpired           = errors.New("El enlace venció. Pide uno nuevo.")
	ErrAccountAlreadyVerified = errors.New("Tu cuenta ya está verificada.")
	ErrUsernameAlreadyExists  = errors.New("Ese nombre de usuario ya está en uso. Elige otro.")
	ErrCurrentPasswordInvalid = errors.New("La contraseña actual no es correcta.")
)

type (
	UserCreateRequest struct {
		Name       string                `json:"name" form:"name" binding:"required,min=2,max=100"`
		Username   *string               `json:"username" form:"username" binding:"omitzero,min=4,max=20"`
		TelpNumber string                `json:"telp_number" form:"telp_number" binding:"omitempty,min=7,max=20"`
		Email      string                `json:"email" form:"email" binding:"required,email"`
		Password   string                `json:"password" form:"password" binding:"required,min=4"`
		Image      *multipart.FileHeader `json:"image" form:"image" swaggerignore:"true"`
	}

	UserResponse struct {
		ID          string  `json:"id"`
		Name        string  `json:"name"`
		Username    *string `json:"username"`
		Email       string  `json:"email"`
		TelpNumber  string  `json:"telp_number"`
		Role        string  `json:"role"`
		RoleLiteral string  `json:"role_literal"`
		ImageUrl    string  `json:"image_url"`
		IsVerified  bool    `json:"is_verified"`
		IsBlocked   bool    `json:"is_blocked"`
		Status      bool    `json:"status"`
	}
	UserUpdateRequest struct {
		Name       string `json:"name" form:"name" binding:"omitempty,min=2,max=100"`
		TelpNumber string `json:"telp_number" form:"telp_number" binding:"omitempty,min=7,max=20"`
		Email      string `json:"email" form:"email" binding:"omitempty,email"`
	}

	// UserMeUpdateRequest permite actualizar perfil sin contraseña.
	UserMeUpdateRequest struct {
		Name       string  `json:"name" binding:"omitempty,min=2,max=100"`
		Username   *string `json:"username" binding:"omitzero,min=4,max=20"`
		TelpNumber string  `json:"telp_number" binding:"omitempty,min=7,max=20"`
		Email      string  `json:"email" binding:"omitempty,email"`
		ImageUrl   *string `json:"image_url" binding:"omitempty"`
	}

	UserChangePasswordRequest struct {
		CurrentPassword string `json:"current_password" binding:"required,min=4"`
		NewPassword     string `json:"new_password" binding:"required,min=4"`
	}

	AdminResetPasswordRequest struct {
		NewPassword string `json:"new_password" binding:"required,min=4"`
	}

	UserUpdateResponse struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		TelpNumber  string `json:"telp_number"`
		Role        string `json:"role"`
		RoleLiteral string `json:"role_literal"`
		Email       string `json:"email"`
		IsVerified  bool   `json:"is_verified"`
	}

	SendVerificationEmailRequest struct {
		Email string `json:"email" form:"email" binding:"required"`
	}

	VerifyEmailRequest struct {
		Email string `json:"email" form:"email" binding:"required,email"`
		OTP   string `json:"otp" form:"otp" binding:"required,len=4"`
	}

	VerifyEmailResponse struct {
		Email      string `json:"email"`
		IsVerified bool   `json:"is_verified"`
	}

	UserLoginRequest struct {
		Email    *string `json:"email" form:"email" binding:"omitempty"`
		Username *string `json:"username" form:"username" binding:"omitempty"`
		Password string  `json:"password" form:"password" binding:"required"`
		// Client es la aplicación desde la que se entra: "web" (SPA) o "mobile" (app). Vacío equivale a "web".
		Client string `json:"client" form:"client" binding:"omitempty"`
	}

	UserBlockRequest struct {
		// pointer para permitir false (desbloquear) y detectar ausencia del campo
		IsBlocked *bool `json:"is_blocked" binding:"required"`
	}

	UserInstalledDeviceResponse struct {
		InstallationID uuid.UUID   `json:"installation_id"`
		Device         DeviceInfo  `json:"device"`
		Vehicle        VehicleInfo `json:"vehicle"`
		InstalledAt    time.Time   `json:"installed_at"`
		Status         bool        `json:"status"`
	}

	DeviceInfo struct {
		IMEI       string `json:"imei"`
		DeviceType string `json:"device_type,omitempty"`
	}

	VehicleInfo struct {
		ID          uuid.UUID `json:"id"`
		Placa       string    `json:"placa"`
		Description *string   `json:"description"`
		Year        *int      `json:"year"`
		Model       string    `json:"model"`
		Make        string    `json:"make"`
		Color       *string   `json:"color,omitempty"`
	}

	UserDevicesAndGroupsResponse struct {
		InstalledDevices []UserInstalledDeviceResponse `json:"installed_devices"`
		DeviceGroups     []GroupDeviceInfo             `json:"device_groups"`
	}

	GroupDeviceInfo struct {
		ID          uuid.UUID                     `json:"id"`
		Name        string                        `json:"name"`
		Description *string                       `json:"description,omitempty"`
		Devices     []UserInstalledDeviceResponse `json:"devices"`
		CreatedAt   time.Time                     `json:"created_at"`
	}

	UserListItemResponse struct {
		ID          string    `json:"id"`
		Name        string    `json:"name"`
		Username    string    `json:"username"`
		Email       string    `json:"email"`
		TelpNumber  string    `json:"telp_number"`
		Role        string    `json:"role"`
		RoleLiteral string    `json:"role_literal"`
		ImageUrl    string    `json:"image_url"`
		IsVerified  bool      `json:"is_verified"`
		IsBlocked   bool      `json:"is_blocked"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
		Status      bool      `json:"status"`
	}

	UserSimpleItemResponse struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Username string `json:"username"`
	}
)

// NormalizeOptionalUsername trata un username vacío o con solo espacios como "no enviado".
func NormalizeOptionalUsername(username *string) *string {
	if username == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*username)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// NormalizeEmail deja el correo recortado y en minúsculas, que es como se guarda y se compara.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
