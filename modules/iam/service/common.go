package service

import (
	"context"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	ReasonClientDisabled    = "client_disabled"
	ReasonModuleDisabled    = "module_disabled"
	ReasonInterfaceDisabled = "interface_disabled"
	ReasonCatalogInactive   = "catalog_inactive"
	ReasonPlatformOnly      = "platform_only"
	ReasonNotGranted        = "not_granted"
	ReasonRoleInactive      = "role_inactive"
	ReasonNoPermission      = "no_permission"

	viewAction   = "view"
	maxCodeSize  = 50
	codeFallback = "rol"
)

var nonCodeChars = regexp.MustCompile(`[^a-z0-9]+`)

type base struct {
	db *gorm.DB
}

// platformDB quita el filtro automático por tenant: cada consulta que lo usa filtra por tenant_id a mano.
func (b *base) platformDB(ctx context.Context) *gorm.DB {
	return b.db.WithContext(tenant.WithPlatformScope(ctx))
}

type grantMap map[string]entities.IamScope

var scopeRank = map[entities.IamScope]int{
	entities.IamScopeOwn:    1,
	entities.IamScopeGroup:  2,
	entities.IamScopeTenant: 3,
}

func validScope(scope entities.IamScope) bool {
	_, ok := scopeRank[scope]
	return ok
}

func scopeCovers(have, want entities.IamScope) bool {
	return scopeRank[have] >= scopeRank[want]
}

func versionOf(moment time.Time) string {
	return moment.UTC().Format(dto.VersionLayout)
}

func nowMicro() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}

func slugify(name string) string {
	code := strings.Trim(nonCodeChars.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if code == "" {
		code = codeFallback
	}
	if len(code) > maxCodeSize {
		code = strings.Trim(code[:maxCodeSize], "-")
	}
	return code
}

type catalogIndex struct {
	clients     map[string]entities.IamClient
	modules     map[string]entities.IamModule
	interfaces  map[string]entities.IamInterface
	permissions map[string]entities.IamPermission
	byInterface map[string][]entities.IamPermission
}

func (b *base) loadCatalog(db *gorm.DB) (*catalogIndex, error) {
	ix := &catalogIndex{
		clients:     map[string]entities.IamClient{},
		modules:     map[string]entities.IamModule{},
		interfaces:  map[string]entities.IamInterface{},
		permissions: map[string]entities.IamPermission{},
		byInterface: map[string][]entities.IamPermission{},
	}
	var clients []entities.IamClient
	if err := db.Find(&clients).Error; err != nil {
		return nil, err
	}
	for _, row := range clients {
		ix.clients[row.Code] = row
	}
	var modules []entities.IamModule
	if err := db.Find(&modules).Error; err != nil {
		return nil, err
	}
	for _, row := range modules {
		ix.modules[row.Code] = row
	}
	var interfaces []entities.IamInterface
	if err := db.Find(&interfaces).Error; err != nil {
		return nil, err
	}
	for _, row := range interfaces {
		ix.interfaces[row.Code] = row
	}
	var permissions []entities.IamPermission
	if err := db.Order("code").Find(&permissions).Error; err != nil {
		return nil, err
	}
	for _, row := range permissions {
		ix.permissions[row.Code] = row
		ix.byInterface[row.InterfaceCode] = append(ix.byInterface[row.InterfaceCode], row)
	}
	return ix, nil
}

type tenantAccess struct {
	clientsOff    map[string]bool
	modulesOff    map[string]bool
	interfacesOff map[string]bool
}

func (b *base) loadTenantAccess(db *gorm.DB, tenantID uuid.UUID) (*tenantAccess, error) {
	access := &tenantAccess{clientsOff: map[string]bool{}, modulesOff: map[string]bool{}, interfacesOff: map[string]bool{}}

	var clients []entities.IamTenantClient
	if err := db.Where("tenant_id = ? AND enabled = false", tenantID).Find(&clients).Error; err != nil {
		return nil, err
	}
	for _, row := range clients {
		access.clientsOff[row.ClientCode] = true
	}
	var modules []entities.IamTenantModule
	if err := db.Where("tenant_id = ? AND enabled = false", tenantID).Find(&modules).Error; err != nil {
		return nil, err
	}
	for _, row := range modules {
		access.modulesOff[row.ModuleCode] = true
	}
	var interfaces []entities.IamTenantInterface
	if err := db.Where("tenant_id = ? AND enabled = false", tenantID).Find(&interfaces).Error; err != nil {
		return nil, err
	}
	for _, row := range interfaces {
		access.interfacesOff[row.InterfaceCode] = true
	}
	return access, nil
}

// interfaceState dice si una interfaz está disponible y, si no, por qué. access nil significa "sin tenant" (plantillas).
func (ix *catalogIndex) interfaceState(access *tenantAccess, code string) (bool, string) {
	iface, ok := ix.interfaces[code]
	if !ok || !iface.Status {
		return false, ReasonCatalogInactive
	}
	if client, ok := ix.clients[iface.ClientCode]; !ok || !client.Status {
		return false, ReasonCatalogInactive
	}
	module, ok := ix.modules[iface.ModuleCode]
	if !ok || !module.Status {
		return false, ReasonCatalogInactive
	}
	if access == nil {
		return true, ""
	}
	switch {
	case access.clientsOff[iface.ClientCode]:
		return false, ReasonClientDisabled
	case access.modulesOff[module.Code]:
		return false, ReasonModuleDisabled
	case access.interfacesOff[code]:
		return false, ReasonInterfaceDisabled
	}
	return true, ""
}

func (ix *catalogIndex) isPlatformPermission(code string) bool {
	permission, ok := ix.permissions[code]
	if !ok {
		return false
	}
	iface, ok := ix.interfaces[permission.InterfaceCode]
	if !ok {
		return false
	}
	return ix.modules[iface.ModuleCode].Kind == entities.IamModuleKindPlatform
}

func (b *base) roleGrants(db *gorm.DB, roleID uuid.UUID) (grantMap, error) {
	var rows []entities.IamRolePermission
	if err := db.Where("role_id = ?", roleID).Find(&rows).Error; err != nil {
		return nil, err
	}
	grants := make(grantMap, len(rows))
	for _, row := range rows {
		grants[row.PermissionCode] = row.Scope
	}
	return grants, nil
}

func (b *base) userRoleID(ctx context.Context, userID, tenantID uuid.UUID) (*uuid.UUID, error) {
	var row struct{ RoleID *uuid.UUID }
	found := b.platformDB(ctx).Table("users").Select("role_id").Where("id = ? AND tenant_id = ?", userID, tenantID).Limit(1).Scan(&row)
	return row.RoleID, found.Error
}

// actorGrants devuelve lo que el actor puede conceder: todo (all) si es de plataforma, o los permisos de su rol.
func (b *base) actorGrants(ctx context.Context, actor dto.Actor) (all bool, grants grantMap, roleID *uuid.UUID, err error) {
	if actor.IsPlatform {
		return true, nil, nil, nil
	}
	roleID, err = b.userRoleID(ctx, actor.UserID, actor.TenantID)
	if err != nil || roleID == nil {
		return false, grantMap{}, roleID, err
	}
	var role entities.IamRole
	found := b.platformDB(ctx).Where("id = ?", *roleID).Limit(1).Find(&role)
	if found.Error != nil {
		return false, nil, roleID, found.Error
	}
	if found.RowsAffected == 0 || !role.Status {
		return false, grantMap{}, roleID, nil
	}
	if role.IsPlatform {
		return true, nil, roleID, nil
	}
	grants, err = b.roleGrants(b.platformDB(ctx), *roleID)
	return false, grants, roleID, err
}

func canGrant(all bool, actor grantMap, permission string, scope entities.IamScope) bool {
	if all {
		return true
	}
	have, ok := actor[permission]
	return ok && scopeCovers(have, scope)
}

// ensureAdminRemains evita que un tenant se quede sin nadie capaz de administrar roles.
func (b *base) ensureAdminRemains(tx *gorm.DB, tenantID uuid.UUID) *dto.Error {
	var count int64
	err := tx.Raw(`
		SELECT COUNT(*) FROM users u
		JOIN iam.roles r ON r.id = u.role_id
		JOIN iam.role_permissions rp ON rp.role_id = r.id
		WHERE u.tenant_id = ? AND u.status = true AND u.is_blocked = false
		  AND r.status = true AND rp.permission_code = ?`, tenantID, dto.PermissionRolesManage).Scan(&count).Error
	if err != nil {
		return dto.NewError(http.StatusInternalServerError, dto.CodeInvalidRequest, err.Error(), nil)
	}
	if count == 0 {
		return dto.NewError(http.StatusConflict, dto.CodeLastAdmin, "La empresa debe conservar al menos un usuario que pueda administrar roles", nil)
	}
	return nil
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func internal(err error) *dto.Error {
	return dto.NewError(http.StatusInternalServerError, dto.CodeInvalidRequest, err.Error(), nil)
}
