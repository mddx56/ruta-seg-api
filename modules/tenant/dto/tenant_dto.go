package dto

import (
	"errors"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/google/uuid"
)

const (
	MESSAGE_SUCCESS_GET_TENANT    = "Tenant obtenido exitosamente"
	MESSAGE_SUCCESS_LIST_TENANTS  = "Tenants obtenidos exitosamente"
	MESSAGE_SUCCESS_CREATE_TENANT = "Tenant creado exitosamente"
	MESSAGE_SUCCESS_UPDATE_TENANT = "Tenant actualizado exitosamente"
	MESSAGE_FAILED_GET_TENANT     = "Error al obtener el tenant"
	MESSAGE_FAILED_CREATE_TENANT  = "Error al crear el tenant"
	MESSAGE_FAILED_UPDATE_TENANT  = "Error al actualizar el tenant"
)

var (
	ErrTenantNotFound  = errors.New("tenant no encontrado")
	ErrTenantInactive  = errors.New("tenant deshabilitado")
	ErrInvalidSlug     = errors.New("slug inválido: solo minúsculas, números y guiones (2 a 50 caracteres)")
	ErrDuplicateSlug   = errors.New("ya existe un tenant con ese slug")
	ErrDuplicateDomain = errors.New("el dominio ya está asignado a otro tenant")
	ErrGoogleDisabled  = errors.New("el login con Google no está habilitado para este tenant")
)

type TenantCreateRequest struct {
	Slug                string                  `json:"slug" binding:"required"`
	Name                string                  `json:"name" binding:"required"`
	Domains             []string                `json:"domains"`
	NotificationsAPIKey *string                 `json:"notifications_api_key"`
	Settings            entities.TenantSettings `json:"settings"`
}

type TenantUpdateRequest struct {
	Name                *string                  `json:"name"`
	Domains             []string                 `json:"domains"`
	NotificationsAPIKey *string                  `json:"notifications_api_key"`
	Settings            *entities.TenantSettings `json:"settings"`
}

type TenantResponse struct {
	ID                     uuid.UUID               `json:"id"`
	Slug                   string                  `json:"slug"`
	Name                   string                  `json:"name"`
	Domains                []string                `json:"domains"`
	Status                 bool                    `json:"status"`
	HasNotificationsAPIKey bool                    `json:"has_notifications_api_key"`
	Settings               entities.TenantSettings `json:"settings"`
}

// PublicTenantResponse es lo que ve cualquier cliente antes de iniciar sesión:
// branding y reglas para pintar formularios, sin datos sensibles.
type PublicTenantResponse struct {
	Slug     string                  `json:"slug"`
	Name     string                  `json:"name"`
	Settings entities.TenantSettings `json:"settings"`
}

func ToPublicResponse(t entities.Tenant) PublicTenantResponse {
	return PublicTenantResponse{Slug: t.Slug, Name: t.Name, Settings: t.Settings}
}

func ToResponse(t entities.Tenant) TenantResponse {
	return TenantResponse{
		ID:                     t.ID,
		Slug:                   t.Slug,
		Name:                   t.Name,
		Domains:                t.Domains,
		Status:                 t.Status,
		HasNotificationsAPIKey: t.NotificationsAPIKey != nil && *t.NotificationsAPIKey != "",
		Settings:               t.Settings,
	}
}
