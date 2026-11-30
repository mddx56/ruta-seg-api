package middlewares

import (
	"errors"
	"net/http"
	"strings"

	tenantDto "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/dto"
	tenantService "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	HeaderTenant = "X-Tenant"
	QueryTenant  = "tenant"

	ContextKeyTenantID = "tenant_id"
	// contextKeyRequestedTenantID es el tenant pedido explícitamente (header o
	// dominio); Authenticate lo compara contra el del token.
	contextKeyRequestedTenantID = "requested_tenant_id"
	contextKeyDefaultTenantID   = "default_tenant_id"
)

// ResolveTenant fija el tenant de cada request antes de que exista sesión
// (login, signup, refresh, endpoints públicos). Authenticate luego lo
// reemplaza por el del token.
func ResolveTenant(tenants tenantService.TenantService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		reqCtx := ctx.Request.Context()
		requestedSlug := ctx.GetHeader(HeaderTenant)
		if requestedSlug == "" {
			// Navegaciones del browser (login con Google) y WebSocket no pueden mandar headers.
			requestedSlug = ctx.Query(QueryTenant)
		}
		resolved, explicit, err := tenants.Resolve(reqCtx, requestedSlug, ctx.GetHeader("Origin"), ctx.Request.Host)
		if err != nil {
			if isInfraPath(ctx.Request.URL.Path) {
				ctx.Next()
				return
			}
			status := http.StatusInternalServerError
			if errors.Is(err, tenantDto.ErrTenantNotFound) {
				status = http.StatusBadRequest
			}
			ctx.AbortWithStatusJSON(status, utils.BuildResponseFailed("Tenant no reconocido", err.Error(), nil))
			return
		}
		if !resolved.Status {
			ctx.AbortWithStatusJSON(http.StatusForbidden, utils.BuildResponseFailed("Tenant no disponible", tenantDto.ErrTenantInactive.Error(), nil))
			return
		}

		if explicit {
			ctx.Set(contextKeyRequestedTenantID, resolved.ID)
		}
		if defaultTenant, err := tenants.Default(reqCtx); err == nil {
			ctx.Set(contextKeyDefaultTenantID, defaultTenant.ID)
		}
		setTenant(ctx, resolved.ID)
		ctx.Next()
	}
}

// applyTokenTenant fija el tenant del token. Los tokens emitidos antes de la
// multi-tenencia no traen tenant_id: todos pertenecen al tenant por defecto.
func applyTokenTenant(ctx *gin.Context, claimTenantID string, role string) bool {
	tokenTenantID, err := uuid.Parse(claimTenantID)
	if err != nil {
		defaultID, ok := ctx.Get(contextKeyDefaultTenantID)
		if !ok {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, utils.BuildResponseFailed("Token inválido", "el token no indica tenant", nil))
			return false
		}
		tokenTenantID = defaultID.(uuid.UUID)
	}

	requested, hasRequested := ctx.Get(contextKeyRequestedTenantID)
	switch {
	case IsSuperAdmin(role) && hasRequested:
		tokenTenantID = requested.(uuid.UUID)
	case hasRequested && requested.(uuid.UUID) != tokenTenantID:
		ctx.AbortWithStatusJSON(http.StatusForbidden, utils.BuildResponseFailed("Acceso denegado", "el token no corresponde a este tenant", nil))
		return false
	}

	setTenant(ctx, tokenTenantID)
	return true
}

func setTenant(ctx *gin.Context, id uuid.UUID) {
	ctx.Set(ContextKeyTenantID, id)
	ctx.Request = ctx.Request.WithContext(tenant.WithTenant(ctx.Request.Context(), id))
}

func isInfraPath(path string) bool {
	return !strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/api/health")
}

// RequestedTenantID devuelve el tenant pedido explícitamente en el request (X-Tenant, ?tenant= o dominio).
func RequestedTenantID(ctx *gin.Context) (uuid.UUID, bool) {
	requested, ok := ctx.Get(contextKeyRequestedTenantID)
	if !ok {
		return uuid.Nil, false
	}
	id, isUUID := requested.(uuid.UUID)
	return id, isUUID
}
