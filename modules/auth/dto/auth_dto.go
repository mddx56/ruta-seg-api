package dto

import (
	"errors"
	"time"

	appDto "github.com/Caknoooo/go-gin-clean-starter/modules/app_version/dto"
	deviceDto "github.com/Caknoooo/go-gin-clean-starter/modules/device/dto"
	tenantDto "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/dto"
	userDto "github.com/Caknoooo/go-gin-clean-starter/modules/user/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
)

const (
	MESSAGE_FAILED_REFRESH_TOKEN        = "Tu sesión venció"
	MESSAGE_SUCCESS_REFRESH_TOKEN       = "renovacion exitosa de token"
	MESSAGE_FAILED_LOGOUT               = "No se pudo cerrar la sesión"
	MESSAGE_SUCCESS_LOGOUT              = "cerrar sesion exitoso"
	MESSAGE_FAILED_SEND_PASSWORD_RESET  = "No se pudo enviar el correo para cambiar la contraseña"
	MESSAGE_SUCCESS_SEND_PASSWORD_RESET = "envio exitoso de solicitud de restablecimiento de contraseña"
	MESSAGE_FAILED_RESET_PASSWORD       = "No se pudo cambiar la contraseña"
	MESSAGE_SUCCESS_RESET_PASSWORD      = "restablecimiento exitoso de contraseña"
	MESSAGE_FAILED_GOOGLE_LOGIN         = "No se pudo entrar con Google"
	MESSAGE_SUCCESS_GOOGLE_LOGIN        = "login con Google exitoso"
)

var (
	ErrRefreshTokenNotFound    = errors.New("Tu sesión venció. Inicia sesión de nuevo.")
	ErrRefreshTokenExpired     = errors.New("Tu sesión venció. Inicia sesión de nuevo.")
	ErrInvalidCredentials      = errors.New("El correo o la contraseña no son correctos.")
	ErrPasswordResetToken      = errors.New("El enlace para cambiar la contraseña no es válido o venció. Pide uno nuevo.")
	ErrUserBlocked             = errors.New("Tu cuenta no tiene acceso. Comunícate con el administrador.")
	ErrUserDisabled            = errors.New("Tu cuenta está desactivada. Comunícate con el administrador.")
	ErrLoginRateLimited        = errors.New("Demasiados intentos fallidos. Espera 15 minutos e inténtalo de nuevo.")
	ErrLoginIdentifierRequired = errors.New("Escribe tu correo o tu nombre de usuario.")
	ErrClientInvalid           = errors.New("El cliente indicado no es válido.")
	ErrClientNotAllowed        = errors.New("Tu cuenta no tiene acceso desde esta aplicación.")
)

type (
	RefreshTokenRequest struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}

	LogoutOthersRequest struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}

	SessionsResponse struct {
		ActiveSessions int64      `json:"active_sessions"`
		LastLoginAt    *time.Time `json:"last_login_at"`
	}

	TokenResponse struct {
		AccessToken  string                          `json:"access_token"`
		RefreshToken string                          `json:"refresh_token"`
		User         userDto.UserResponse            `json:"user"`
		App          *appDto.AppVersionResponse      `json:"app"`
		Tenant       *tenantDto.PublicTenantResponse `json:"tenant"`
		Client       string                          `json:"client"`
		TenantID     string                          `json:"-"`
		Access       *authz.Access                   `json:"access,omitempty"`
		Vehicles     []deviceDto.CategorizedDevice   `json:"vehicles"`
	}

	SendPasswordResetRequest struct {
		Email string `json:"email" binding:"required,email"`
	}

	ResetPasswordRequest struct {
		Token       string `json:"token" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=4"`
	}
)
