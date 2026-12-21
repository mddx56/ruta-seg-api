package authz

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Access es lo que el cliente necesita al iniciar sesión: el rol, el menú permitido y los permisos con su alcance.
type Access struct {
	Client      string            `json:"client"`
	Role        *AccessRole       `json:"role"`
	AllAccess   bool              `json:"all_access"`
	Modules     []AccessModule    `json:"modules"`
	Permissions map[string]string `json:"permissions"`
}

type AccessRole struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

type AccessModule struct {
	Code       string            `json:"code"`
	Label      string            `json:"label"`
	Icon       *string           `json:"icon,omitempty"`
	Sort       int               `json:"sort"`
	Interfaces []AccessInterface `json:"interfaces"`
}

type AccessInterface struct {
	Code    string            `json:"code"`
	Label   string            `json:"label"`
	Link    string            `json:"link"`
	Icon    *string           `json:"icon,omitempty"`
	Sort    int               `json:"sort"`
	Actions map[string]string `json:"actions"`
}

// Allows indica si la sesión tiene el permiso y con qué alcance.
func (a Access) Allows(permission Permission) (string, bool) {
	if a.AllAccess {
		return "tenant", true
	}
	scope, ok := a.Permissions[string(permission)]
	return scope, ok
}

type catalogRow struct {
	ModuleCode       string
	ModuleLabel      string
	ModuleIcon       *string
	ModuleSort       int
	InterfaceCode    string
	InterfaceLabel   string
	InterfaceLink    string
	InterfaceIcon    *string
	InterfaceSort    int
	PermissionCode   string
	PermissionAction string
}

const catalogQuery = `
	SELECT m.code AS module_code, m.label AS module_label, m.icon AS module_icon, m.sort AS module_sort,
	       i.code AS interface_code, i.label AS interface_label, i.link AS interface_link, i.icon AS interface_icon, i.sort AS interface_sort,
	       p.code AS permission_code, p.action AS permission_action
	FROM iam.permissions p
	JOIN iam.interfaces i ON i.code = p.interface_code AND i.status = true
	JOIN iam.modules m ON m.code = i.module_code AND m.status = true
	JOIN iam.clients c ON c.code = i.client_code AND c.status = true
	WHERE p.deprecated_at IS NULL AND i.client_code = ?`

type roleRow struct {
	ID   uuid.UUID
	Code string
	Name string
}

// Access arma el bloque de acceso del usuario para el cliente de su sesión. Sale de Redis y solo se recalcula si falta.
func (a *Authorizer) Access(ctx context.Context, userID, tenantID uuid.UUID, client Client) (Access, error) {
	key := fmt.Sprintf(accessKeyFmt, tenantID, userID, client)

	var cached Access
	hit, epoch, redisErr := a.cache.Get(ctx, key, &cached)
	if redisErr == nil && hit {
		return cached, nil
	}

	value, err, _ := a.group.Do(key, func() (any, error) {
		return a.buildAccess(ctx, userID, tenantID, client)
	})
	if err != nil {
		return Access{}, err
	}
	access := value.(Access)
	if redisErr == nil {
		a.cache.Set(ctx, key, epoch, access, cacheTTL)
	}
	return access, nil
}

func (a *Authorizer) buildAccess(ctx context.Context, userID, tenantID uuid.UUID, client Client) (Access, error) {
	effective, err := a.compute(ctx, userID, tenantID, client)
	if err != nil {
		return Access{}, err
	}

	access := Access{Client: string(client), AllAccess: effective.All, Modules: []AccessModule{}, Permissions: map[string]string{}}
	if !effective.Active {
		return access, nil
	}

	db := a.db.WithContext(tenant.WithPlatformScope(ctx))

	var role roleRow
	found := db.Table("users u").Select("r.id AS id, r.code AS code, r.name AS name").
		Joins("JOIN iam.roles r ON r.id = u.role_id").Where("u.id = ?", userID).Limit(1).Scan(&role)
	if found.Error != nil {
		return Access{}, found.Error
	}
	if found.RowsAffected > 0 {
		access.Role = &AccessRole{ID: role.ID, Code: role.Code, Name: role.Name}
	}

	var rows []catalogRow
	if err := db.Raw(catalogQuery, string(client)).Scan(&rows).Error; err != nil {
		return Access{}, err
	}

	modules := map[string]*AccessModule{}
	interfaces := map[string]*AccessInterface{}
	for _, row := range rows {
		permission := Permission(row.PermissionCode)
		scope, allowed := effective.Allows(permission)
		if !allowed {
			continue
		}
		access.Permissions[row.PermissionCode] = scope

		module, ok := modules[row.ModuleCode]
		if !ok {
			module = &AccessModule{Code: row.ModuleCode, Label: row.ModuleLabel, Icon: row.ModuleIcon, Sort: row.ModuleSort}
			modules[row.ModuleCode] = module
		}
		iface, ok := interfaces[row.InterfaceCode]
		if !ok {
			module.Interfaces = append(module.Interfaces, AccessInterface{
				Code: row.InterfaceCode, Label: row.InterfaceLabel, Link: row.InterfaceLink,
				Icon: row.InterfaceIcon, Sort: row.InterfaceSort, Actions: map[string]string{},
			})
			iface = &module.Interfaces[len(module.Interfaces)-1]
			interfaces[row.InterfaceCode] = iface
		}
		iface.Actions[row.PermissionAction] = scope
	}

	for _, module := range modules {
		sort.Slice(module.Interfaces, func(i, j int) bool { return module.Interfaces[i].Sort < module.Interfaces[j].Sort })
		access.Modules = append(access.Modules, *module)
	}
	sort.Slice(access.Modules, func(i, j int) bool { return access.Modules[i].Sort < access.Modules[j].Sort })
	return access, nil
}

// SessionPermission arma el código del permiso de iniciar sesión del cliente.
func SessionPermission(client Client) Permission {
	return Permission(strings.Join([]string{string(client), "core", "session", "login"}, "."))
}

// MonitoringPermission es el permiso que da acceso al mapa de monitoreo del cliente.
func MonitoringPermission(client Client) Permission {
	if client == ClientMobile {
		return Permission("mobile.monitoring.map.view")
	}
	return Permission("web.monitoring.live.view")
}

// MeHandler responde con el acceso de la sesión actual (rol, menú y permisos del cliente del token). Va después de Authenticate.
func MeHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		userID, err := uuid.Parse(ctx.GetString(ContextKeyUserID))
		tenantID, hasTenant := tenant.FromContext(ctx.Request.Context())
		if defaultAuthorizer == nil || err != nil || !hasTenant {
			reject(ctx, http.StatusUnauthorized, CodeUnauthenticated, "Sesión inválida", nil)
			return
		}
		client := Client(ctx.GetString(ContextKeyClient))
		if client == "" {
			client = ClientWeb
		}
		access, err := defaultAuthorizer.Access(ctx.Request.Context(), userID, tenantID, client)
		if err != nil {
			reject(ctx, http.StatusServiceUnavailable, CodePermissionDenied, "No se pudo cargar el acceso", nil)
			return
		}
		ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("acceso de la sesión", access))
	}
}
