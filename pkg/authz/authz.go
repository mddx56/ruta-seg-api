// Package authz decide si un usuario puede ejecutar una acción según su rol y lo que su tenant tiene habilitado.
// Los roles son datos (schema iam): ningún código compara nombres de rol.
package authz

import (
	"context"
	"net/http"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/epochcache"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

type Client string

type Permission string

const (
	ClientWeb    Client = "web"
	ClientMobile Client = "mobile"

	ContextKeyClient = "client"
	ContextKeyUserID = "user_id"
	ContextKeyScope  = "authz_scope"

	CodeUnauthenticated  = "unauthenticated"
	CodeClientNotAllowed = "client_not_allowed"
	CodeModuleDisabled   = "module_disabled"
	CodePermissionDenied = "permission_denied"

	actionSeparator = "."
	viewAction      = "view"
	platformKind    = "platform"
)

type Requirement struct {
	Client      Client
	Permissions []Permission
}

func Web(permissions ...Permission) Requirement {
	return Requirement{Client: ClientWeb, Permissions: permissions}
}

func Mobile(permissions ...Permission) Requirement {
	return Requirement{Client: ClientMobile, Permissions: permissions}
}

type Effective struct {
	Active bool
	All    bool
	Grants map[Permission]string
	// Standalone son los permisos cuya interfaz no declara la acción view (como el login): no exigen view.
	Standalone map[Permission]bool
}

// Allows exige el permiso y el view de su interfaz; el acceso total (rol de plataforma) lo concede todo.
func (e Effective) Allows(permission Permission) (string, bool) {
	if !e.Active {
		return "", false
	}
	if e.All {
		return "tenant", true
	}
	scope, granted := e.Grants[permission]
	if !granted {
		return "", false
	}
	if view := viewOf(permission); view != permission && !e.Standalone[permission] {
		if _, hasView := e.Grants[view]; !hasView {
			return "", false
		}
	}
	return scope, true
}

func viewOf(permission Permission) Permission {
	code := string(permission)
	cut := strings.LastIndex(code, actionSeparator)
	if cut < 0 {
		return permission
	}
	return Permission(code[:cut+1] + viewAction)
}

func interfaceOf(permission Permission) string {
	code := string(permission)
	cut := strings.LastIndex(code, actionSeparator)
	if cut < 0 {
		return code
	}
	return code[:cut]
}

type Authorizer struct {
	db    *gorm.DB
	cache *epochcache.Cache
	group singleflight.Group
}

// NewAuthorizer lee siempre de Redis y recalcula desde Postgres solo si la clave no existe.
// Con redis nil o caído decide desde Postgres.
func NewAuthorizer(db *gorm.DB, redisClient *redis.Client) *Authorizer {
	return &Authorizer{db: db, cache: epochcache.New(redisClient, epochKey)}
}

// Default devuelve el autorizador fijado al arrancar.
func Default() *Authorizer {
	return defaultAuthorizer
}

var defaultAuthorizer *Authorizer

// SetDefault fija el autorizador que usan los middlewares Require; se llama una vez al arrancar.
func SetDefault(authorizer *Authorizer) {
	defaultAuthorizer = authorizer
}

type userRow struct {
	Status     bool
	IsBlocked  bool
	RoleID     *uuid.UUID
	RoleStatus *bool
	IsPlatform *bool
}

type grantRow struct {
	Code       string
	Scope      string
	Standalone bool
}

const grantsQuery = `
	SELECT rp.permission_code AS code, rp.scope AS scope,
	       NOT EXISTS (SELECT 1 FROM iam.permissions v WHERE v.interface_code = p.interface_code AND v.action = 'view' AND v.deprecated_at IS NULL) AS standalone
	FROM iam.role_permissions rp
	JOIN iam.permissions p ON p.code = rp.permission_code AND p.deprecated_at IS NULL
	JOIN iam.interfaces i ON i.code = p.interface_code AND i.status = true
	JOIN iam.modules m ON m.code = i.module_code AND m.status = true AND m.kind <> ?
	JOIN iam.clients c ON c.code = i.client_code AND c.status = true
	WHERE rp.role_id = ? AND i.client_code = ?
	  AND NOT EXISTS (SELECT 1 FROM iam.tenant_clients tc WHERE tc.tenant_id = ? AND tc.client_code = i.client_code AND tc.enabled = false)
	  AND NOT EXISTS (SELECT 1 FROM iam.tenant_modules tm WHERE tm.tenant_id = ? AND tm.module_code = m.code AND tm.enabled = false)
	  AND NOT EXISTS (SELECT 1 FROM iam.tenant_interfaces ti WHERE ti.tenant_id = ? AND ti.interface_code = i.code AND ti.enabled = false)`

// compute calcula desde Postgres lo que el usuario puede hacer en el cliente de su sesión: rol activo ∩ lo habilitado en el tenant.
func (a *Authorizer) compute(ctx context.Context, userID, tenantID uuid.UUID, client Client) (Effective, error) {
	db := a.db.WithContext(tenant.WithPlatformScope(ctx))

	var user userRow
	found := db.Table("users u").
		Select("u.status, u.is_blocked, u.role_id, r.status AS role_status, r.is_platform AS is_platform").
		Joins("LEFT JOIN iam.roles r ON r.id = u.role_id").
		Where("u.id = ?", userID).Limit(1).Scan(&user)
	if found.Error != nil {
		return Effective{}, found.Error
	}
	if found.RowsAffected == 0 || !user.Status || user.IsBlocked {
		return Effective{}, nil
	}

	result := Effective{Active: true, Grants: map[Permission]string{}, Standalone: map[Permission]bool{}}
	if user.RoleID == nil || user.RoleStatus == nil || !*user.RoleStatus {
		return result, nil
	}
	if user.IsPlatform != nil && *user.IsPlatform {
		result.All = true
		return result, nil
	}

	var rows []grantRow
	if err := db.Raw(grantsQuery, platformKind, *user.RoleID, string(client), tenantID, tenantID, tenantID).Scan(&rows).Error; err != nil {
		return Effective{}, err
	}
	for _, row := range rows {
		result.Grants[Permission(row.Code)] = row.Scope
		if row.Standalone {
			result.Standalone[Permission(row.Code)] = true
		}
	}
	return result, nil
}

// denyReason distingue por qué se deniega para devolver un código útil: cliente, módulo o interfaz apagados en el tenant, o falta del permiso.
func (a *Authorizer) denyReason(ctx context.Context, tenantID uuid.UUID, client Client, permission Permission) string {
	db := a.db.WithContext(tenant.WithPlatformScope(ctx))

	var clientOff int64
	if err := db.Table("iam.tenant_clients").Where("tenant_id = ? AND client_code = ? AND enabled = false", tenantID, string(client)).Count(&clientOff).Error; err == nil && clientOff > 0 {
		return CodeClientNotAllowed
	}

	var interfaceOff int64
	err := db.Raw(`
		SELECT (SELECT COUNT(*) FROM iam.tenant_interfaces ti WHERE ti.tenant_id = ? AND ti.interface_code = i.code AND ti.enabled = false)
		     + (SELECT COUNT(*) FROM iam.tenant_modules tm WHERE tm.tenant_id = ? AND tm.module_code = i.module_code AND tm.enabled = false)
		FROM iam.interfaces i WHERE i.code = ?`, tenantID, tenantID, interfaceOf(permission)).Scan(&interfaceOff).Error
	if err == nil && interfaceOff > 0 {
		return CodeModuleDisabled
	}
	return CodePermissionDenied
}

// Require deja pasar si el rol del usuario concede alguno de los permisos declarados para el cliente de su sesión.
// Va después de Authenticate, que fija user_id, tenant y client.
func Require(requirements ...Requirement) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if defaultAuthorizer == nil {
			reject(ctx, http.StatusServiceUnavailable, CodePermissionDenied, "Autorización no inicializada", nil)
			return
		}

		userID, err := uuid.Parse(ctx.GetString(ContextKeyUserID))
		tenantID, hasTenant := tenant.FromContext(ctx.Request.Context())
		if err != nil || !hasTenant {
			reject(ctx, http.StatusUnauthorized, CodeUnauthenticated, "Sesión inválida", nil)
			return
		}

		client := Client(ctx.GetString(ContextKeyClient))
		if client == "" {
			client = ClientWeb
		}

		var required []Permission
		for _, requirement := range requirements {
			if requirement.Client == client {
				required = requirement.Permissions
				break
			}
		}
		if len(required) == 0 {
			reject(ctx, http.StatusForbidden, CodeClientNotAllowed, "Este endpoint no está disponible para el cliente de la sesión", nil)
			return
		}

		effective, err := defaultAuthorizer.Effective(ctx.Request.Context(), userID, tenantID, client)
		if err != nil {
			reject(ctx, http.StatusServiceUnavailable, CodePermissionDenied, "No se pudieron verificar los permisos", nil)
			return
		}
		if !effective.Active {
			reject(ctx, http.StatusUnauthorized, CodeUnauthenticated, "Usuario inactivo o bloqueado", nil)
			return
		}

		for _, permission := range required {
			if scope, ok := effective.Allows(permission); ok {
				ctx.Set(ContextKeyScope, scope)
				ctx.Next()
				return
			}
		}

		reason := defaultAuthorizer.denyReason(ctx.Request.Context(), tenantID, client, required[0])
		reject(ctx, http.StatusForbidden, reason, "Acceso denegado: te falta un permiso para esta acción", required)
	}
}

func reject(ctx *gin.Context, status int, code, message string, required []Permission) {
	data := gin.H{"code": code}
	if len(required) > 0 {
		data["required"] = required
	}
	ctx.AbortWithStatusJSON(status, utils.BuildResponseFailed(message, code, data))
}
