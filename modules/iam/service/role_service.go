package service

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RoleService interface {
	List(ctx context.Context, actor dto.Actor, template bool, filter dto.RoleFilter) ([]dto.RoleSummary, *dto.Error)
	Get(ctx context.Context, actor dto.Actor, id uuid.UUID) (dto.RoleDetail, *dto.Error)
	Create(ctx context.Context, actor dto.Actor, template bool, req dto.RoleCreateRequest) (dto.RoleSummary, *dto.Error)
	Copy(ctx context.Context, actor dto.Actor, id uuid.UUID, req dto.RoleCopyRequest) (dto.RoleCopyResponse, *dto.Error)
	Update(ctx context.Context, actor dto.Actor, id uuid.UUID, req dto.RoleUpdateRequest) (dto.RoleSummary, *dto.Error)
	SetDefault(ctx context.Context, actor dto.Actor, id uuid.UUID) *dto.Error
	PreviewPermissions(ctx context.Context, actor dto.Actor, id uuid.UUID, req dto.PermissionsRequest) (dto.PermissionsDiff, *dto.Error)
	ReplacePermissions(ctx context.Context, actor dto.Actor, id uuid.UUID, req dto.PermissionsRequest) (dto.PermissionsDiff, *dto.Error)
	Delete(ctx context.Context, actor dto.Actor, id uuid.UUID, reassignTo *uuid.UUID) *dto.Error
	Users(ctx context.Context, actor dto.Actor, id uuid.UUID) ([]dto.RoleUser, *dto.Error)
}

type roleService struct {
	base
}

func NewRoleService(injector *do.Injector) (RoleService, error) {
	return &roleService{base{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}}, nil
}

func (s *roleService) summarize(role entities.IamRole, users, permissions, copies int) dto.RoleSummary {
	return dto.RoleSummary{
		ID: role.ID, Code: role.Code, Name: role.Name, Description: role.Description,
		IsDefault: role.IsDefault, IsTemplate: role.IsTemplate, Status: role.Status,
		Users: users, Permissions: permissions, Copies: copies, Version: versionOf(role.UpdatedAt),
	}
}

func (s *roleService) counts(ctx context.Context, ids []uuid.UUID) (users, permissions, copies map[uuid.UUID]int, err error) {
	users, permissions, copies = map[uuid.UUID]int{}, map[uuid.UUID]int{}, map[uuid.UUID]int{}
	if len(ids) == 0 {
		return
	}
	type pair struct {
		ID    uuid.UUID
		Total int
	}
	load := func(query string, into map[uuid.UUID]int) error {
		var rows []pair
		if err := s.platformDB(ctx).Raw(query, ids).Scan(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			into[row.ID] = row.Total
		}
		return nil
	}
	if err = load("SELECT role_id AS id, COUNT(*) AS total FROM users WHERE role_id IN ? GROUP BY role_id", users); err != nil {
		return
	}
	if err = load("SELECT role_id AS id, COUNT(*) AS total FROM iam.role_permissions WHERE role_id IN ? GROUP BY role_id", permissions); err != nil {
		return
	}
	err = load("SELECT copied_from_role_id AS id, COUNT(*) AS total FROM iam.roles WHERE copied_from_role_id IN ? GROUP BY copied_from_role_id", copies)
	return
}

// loadManaged devuelve un rol que el actor puede administrar: del tenant del actor, o plantilla si el actor es de plataforma.
func (s *roleService) loadManaged(ctx context.Context, db *gorm.DB, actor dto.Actor, id uuid.UUID) (entities.IamRole, *dto.Error) {
	var role entities.IamRole
	found := db.Where("id = ?", id).Limit(1).Find(&role)
	if found.Error != nil {
		return role, internal(found.Error)
	}
	if found.RowsAffected == 0 {
		return role, dto.NotFound("Rol no encontrado")
	}
	if role.IsPlatform {
		return role, dto.NewError(http.StatusForbidden, dto.CodeProtectedRole, "Este rol está protegido", nil)
	}
	if role.IsTemplate {
		if !actor.IsPlatform {
			return role, dto.NotFound("Rol no encontrado")
		}
		return role, nil
	}
	if role.TenantID == nil || *role.TenantID != actor.TenantID {
		return role, dto.NotFound("Rol no encontrado")
	}
	return role, nil
}

func (s *roleService) forbidSelf(ctx context.Context, actor dto.Actor, role entities.IamRole) *dto.Error {
	if actor.IsPlatform {
		return nil
	}
	own, err := s.userRoleID(ctx, actor.UserID, actor.TenantID)
	if err != nil {
		return internal(err)
	}
	if own != nil && *own == role.ID {
		return dto.NewError(http.StatusForbidden, dto.CodeSelfModification, "No puedes modificar tu propio rol", nil)
	}
	return nil
}

func (s *roleService) uniqueCode(db *gorm.DB, tenantID *uuid.UUID, name string) (string, error) {
	code := slugify(name)
	candidate := code
	for attempt := 2; ; attempt++ {
		query := db.Model(&entities.IamRole{}).Where("code = ?", candidate)
		if tenantID == nil {
			query = query.Where("tenant_id IS NULL")
		} else {
			query = query.Where("tenant_id = ?", *tenantID)
		}
		var existing int64
		if err := query.Count(&existing).Error; err != nil {
			return "", err
		}
		if existing == 0 {
			return candidate, nil
		}
		suffix := fmt.Sprintf("-%d", attempt)
		base := code
		if len(base)+len(suffix) > maxCodeSize {
			base = base[:maxCodeSize-len(suffix)]
		}
		candidate = base + suffix
	}
}

func (s *roleService) List(ctx context.Context, actor dto.Actor, template bool, filter dto.RoleFilter) ([]dto.RoleSummary, *dto.Error) {
	query := s.platformDB(ctx).Model(&entities.IamRole{}).Where("is_platform = false")
	if template {
		query = query.Where("tenant_id IS NULL AND is_template = true")
	} else {
		query = query.Where("tenant_id = ? AND is_template = false", actor.TenantID)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		query = query.Where("name ILIKE ?", "%"+q+"%")
	}
	switch filter.Status {
	case "active":
		query = query.Where("status = true")
	case "inactive":
		query = query.Where("status = false")
	}
	var roles []entities.IamRole
	if err := query.Order("name").Find(&roles).Error; err != nil {
		return nil, internal(err)
	}
	ids := make([]uuid.UUID, 0, len(roles))
	for _, role := range roles {
		ids = append(ids, role.ID)
	}
	users, permissions, copies, err := s.counts(ctx, ids)
	if err != nil {
		return nil, internal(err)
	}
	result := make([]dto.RoleSummary, 0, len(roles))
	for _, role := range roles {
		result = append(result, s.summarize(role, users[role.ID], permissions[role.ID], copies[role.ID]))
	}
	return result, nil
}

func (s *roleService) Get(ctx context.Context, actor dto.Actor, id uuid.UUID) (dto.RoleDetail, *dto.Error) {
	db := s.platformDB(ctx)
	role, apiErr := s.loadManaged(ctx, db, actor, id)
	if apiErr != nil {
		return dto.RoleDetail{}, apiErr
	}
	grants, err := s.roleGrants(db, role.ID)
	if err != nil {
		return dto.RoleDetail{}, internal(err)
	}
	users, permissions, copies, err := s.counts(ctx, []uuid.UUID{role.ID})
	if err != nil {
		return dto.RoleDetail{}, internal(err)
	}
	detail := dto.RoleDetail{RoleSummary: s.summarize(role, users[role.ID], permissions[role.ID], copies[role.ID]), Grants: make([]dto.RoleGrant, 0, len(grants))}
	for code, scope := range grants {
		detail.Grants = append(detail.Grants, dto.RoleGrant{Permission: code, Scope: scope})
	}
	sort.Slice(detail.Grants, func(i, j int) bool { return detail.Grants[i].Permission < detail.Grants[j].Permission })
	return detail, nil
}

func (s *roleService) Create(ctx context.Context, actor dto.Actor, template bool, req dto.RoleCreateRequest) (dto.RoleSummary, *dto.Error) {
	if template && !actor.IsPlatform {
		return dto.RoleSummary{}, dto.NewError(http.StatusForbidden, dto.CodeProtectedRole, "Solo la plataforma administra plantillas", nil)
	}
	var created entities.IamRole
	err := s.platformDB(ctx).Transaction(func(tx *gorm.DB) error {
		var tenantID *uuid.UUID
		if !template {
			id := actor.TenantID
			tenantID = &id
		}
		code, err := s.uniqueCode(tx, tenantID, req.Name)
		if err != nil {
			return err
		}
		description := strings.TrimSpace(req.Description)
		created = entities.IamRole{TenantID: tenantID, Code: code, Name: strings.TrimSpace(req.Name), IsTemplate: template, CreatedByID: &actor.UserID}
		if description != "" {
			created.Description = &description
		}
		if err := tx.Create(&created).Error; err != nil {
			return err
		}
		return recordAudit(tx, actor, tenantID, entities.IamAuditEntityRole, created.ID.String(), "Creó el rol «"+created.Name+"»", nil, map[string]any{"name": created.Name, "template": template})
	})
	if err != nil {
		return dto.RoleSummary{}, internal(err)
	}
	return s.summarize(created, 0, 0, 0), nil
}

func (s *roleService) Copy(ctx context.Context, actor dto.Actor, id uuid.UUID, req dto.RoleCopyRequest) (dto.RoleCopyResponse, *dto.Error) {
	db := s.platformDB(ctx)
	var source entities.IamRole
	found := db.Where("id = ?", id).Limit(1).Find(&source)
	if found.Error != nil {
		return dto.RoleCopyResponse{}, internal(found.Error)
	}
	if found.RowsAffected == 0 || source.IsPlatform {
		return dto.RoleCopyResponse{}, dto.NotFound("Rol no encontrado")
	}
	if !source.IsTemplate && (source.TenantID == nil || *source.TenantID != actor.TenantID) {
		return dto.RoleCopyResponse{}, dto.NotFound("Rol no encontrado")
	}

	ix, err := s.loadCatalog(db)
	if err != nil {
		return dto.RoleCopyResponse{}, internal(err)
	}
	access, err := s.loadTenantAccess(db, actor.TenantID)
	if err != nil {
		return dto.RoleCopyResponse{}, internal(err)
	}
	sourceGrants, err := s.roleGrants(db, source.ID)
	if err != nil {
		return dto.RoleCopyResponse{}, internal(err)
	}
	all, actorGrants, _, err := s.actorGrants(ctx, actor)
	if err != nil {
		return dto.RoleCopyResponse{}, internal(err)
	}

	kept := grantMap{}
	skipped := []string{}
	for code, scope := range sourceGrants {
		permission, ok := ix.permissions[code]
		enabled, _ := ix.interfaceState(access, permission.InterfaceCode)
		if !ok || permission.DeprecatedAt != nil || ix.isPlatformPermission(code) || !enabled || !canGrant(all, actorGrants, code, scope) {
			skipped = append(skipped, code)
			continue
		}
		kept[code] = scope
	}
	sort.Strings(skipped)

	var created entities.IamRole
	err = db.Transaction(func(tx *gorm.DB) error {
		tenantID := actor.TenantID
		code, err := s.uniqueCode(tx, &tenantID, req.Name)
		if err != nil {
			return err
		}
		description := strings.TrimSpace(req.Description)
		created = entities.IamRole{TenantID: &tenantID, Code: code, Name: strings.TrimSpace(req.Name), CopiedFromRoleID: &source.ID, CreatedByID: &actor.UserID}
		if description != "" {
			created.Description = &description
		}
		if err := tx.Create(&created).Error; err != nil {
			return err
		}
		for permission, scope := range kept {
			if err := tx.Create(&entities.IamRolePermission{RoleID: created.ID, PermissionCode: permission, Scope: scope}).Error; err != nil {
				return err
			}
		}
		return recordAudit(tx, actor, &tenantID, entities.IamAuditEntityRole, created.ID.String(),
			"Copió «"+source.Name+"» como «"+created.Name+"»", nil, map[string]any{"name": created.Name, "copied_from": source.ID.String(), "permissions": len(kept), "skipped": len(skipped)})
	})
	if err != nil {
		return dto.RoleCopyResponse{}, internal(err)
	}
	return dto.RoleCopyResponse{Role: s.summarize(created, 0, len(kept), 0), Skipped: skipped}, nil
}

func (s *roleService) Update(ctx context.Context, actor dto.Actor, id uuid.UUID, req dto.RoleUpdateRequest) (dto.RoleSummary, *dto.Error) {
	db := s.platformDB(ctx)
	role, apiErr := s.loadManaged(ctx, db, actor, id)
	if apiErr != nil {
		return dto.RoleSummary{}, apiErr
	}
	deactivating := req.Status != nil && !*req.Status && role.Status
	if deactivating {
		if role.IsDefault {
			return dto.RoleSummary{}, dto.NewError(http.StatusConflict, dto.CodeDefaultRoleRequired, "Elige otro rol por defecto antes de desactivar este", nil)
		}
		if apiErr := s.forbidSelf(ctx, actor, role); apiErr != nil {
			return dto.RoleSummary{}, apiErr
		}
	}

	before := map[string]any{"name": role.Name, "status": role.Status}
	updates := map[string]any{"updated_at": nowMicro()}
	if req.Name != nil {
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		updates["description"] = strings.TrimSpace(*req.Description)
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&entities.IamRole{}).Where("id = ?", role.ID).Updates(updates).Error; err != nil {
			return err
		}
		if deactivating && !actor.IsPlatform && !role.IsTemplate {
			if apiErr := s.ensureAdminRemains(tx, actor.TenantID); apiErr != nil {
				return apiErr
			}
		}
		after := map[string]any{"name": updates["name"], "status": updates["status"]}
		return recordAudit(tx, actor, role.TenantID, entities.IamAuditEntityRole, role.ID.String(), "Editó el rol «"+role.Name+"»", before, after)
	})
	if err != nil {
		return dto.RoleSummary{}, asAPIError(err)
	}
	updated, apiErr := s.loadManaged(ctx, db, actor, id)
	if apiErr != nil {
		return dto.RoleSummary{}, apiErr
	}
	users, permissions, copies, err := s.counts(ctx, []uuid.UUID{id})
	if err != nil {
		return dto.RoleSummary{}, internal(err)
	}
	return s.summarize(updated, users[id], permissions[id], copies[id]), nil
}

func (s *roleService) SetDefault(ctx context.Context, actor dto.Actor, id uuid.UUID) *dto.Error {
	db := s.platformDB(ctx)
	role, apiErr := s.loadManaged(ctx, db, actor, id)
	if apiErr != nil {
		return apiErr
	}
	if role.IsTemplate {
		return dto.Invalid("Una plantilla no puede ser el rol por defecto")
	}
	if !role.Status {
		return dto.NewError(http.StatusConflict, dto.CodeInactiveRole, "El rol por defecto debe estar activo", nil)
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&entities.IamRole{}).Where("tenant_id = ? AND is_default = true", actor.TenantID).Update("is_default", false).Error; err != nil {
			return err
		}
		if err := tx.Model(&entities.IamRole{}).Where("id = ?", role.ID).Updates(map[string]any{"is_default": true, "updated_at": nowMicro()}).Error; err != nil {
			return err
		}
		return recordAudit(tx, actor, role.TenantID, entities.IamAuditEntityRole, role.ID.String(), "Marcó «"+role.Name+"» como rol por defecto", nil, map[string]any{"is_default": true})
	})
	if err != nil {
		return internal(err)
	}
	return nil
}

func (s *roleService) Users(ctx context.Context, actor dto.Actor, id uuid.UUID) ([]dto.RoleUser, *dto.Error) {
	db := s.platformDB(ctx)
	role, apiErr := s.loadManaged(ctx, db, actor, id)
	if apiErr != nil {
		return nil, apiErr
	}
	rows := []dto.RoleUser{}
	if role.IsTemplate {
		return rows, nil
	}
	if err := db.Table("users").Select("id, name, email").Where("tenant_id = ? AND role_id = ?", actor.TenantID, role.ID).Order("name").Scan(&rows).Error; err != nil {
		return nil, internal(err)
	}
	return rows, nil
}

// computeDiff valida el estado final pedido para los permisos de un rol y calcula qué cambia respecto al actual.
func (s *roleService) computeDiff(ctx context.Context, db *gorm.DB, actor dto.Actor, role entities.IamRole, req dto.PermissionsRequest) (dto.PermissionsDiff, grantMap, *dto.Error) {
	diff := dto.PermissionsDiff{RoleID: role.ID, Added: []string{}, Removed: []string{}, ChangedScope: []dto.ScopeChange{}, Version: versionOf(role.UpdatedAt)}

	if req.ExpectedVersion != "" && req.ExpectedVersion != diff.Version {
		return diff, nil, dto.NewError(http.StatusConflict, dto.CodeRoleModified, "El rol cambió mientras lo editabas", map[string]any{"current_version": diff.Version})
	}
	if apiErr := s.forbidSelf(ctx, actor, role); apiErr != nil {
		return diff, nil, apiErr
	}

	ix, err := s.loadCatalog(db)
	if err != nil {
		return diff, nil, internal(err)
	}
	var access *tenantAccess
	if !role.IsTemplate {
		if access, err = s.loadTenantAccess(db, actor.TenantID); err != nil {
			return diff, nil, internal(err)
		}
	}

	desired := grantMap{}
	for _, grant := range req.Grants {
		permission, ok := ix.permissions[grant.Permission]
		if !ok || permission.DeprecatedAt != nil {
			return diff, nil, dto.NewError(http.StatusUnprocessableEntity, dto.CodeUnknownPermission, "Permiso desconocido: "+grant.Permission, map[string]any{"permission": grant.Permission})
		}
		if grant.Scope == "" {
			grant.Scope = entities.IamScopeTenant
		}
		if !validScope(grant.Scope) {
			return diff, nil, dto.NewError(http.StatusUnprocessableEntity, dto.CodeInvalidScope, "Alcance inválido para "+grant.Permission, map[string]any{"permission": grant.Permission})
		}
		if ix.isPlatformPermission(grant.Permission) {
			return diff, nil, dto.NewError(http.StatusUnprocessableEntity, dto.CodeProtectedPermission, "Un rol no puede incluir permisos de plataforma", map[string]any{"permission": grant.Permission})
		}
		if enabled, reason := ix.interfaceState(access, permission.InterfaceCode); !enabled {
			return diff, nil, dto.NewError(http.StatusUnprocessableEntity, dto.CodeModuleDisabled, "La interfaz de "+grant.Permission+" no está disponible", map[string]any{"permission": grant.Permission, "reason": reason})
		}
		desired[grant.Permission] = grant.Scope
	}

	missingView := map[string]bool{}
	for code := range desired {
		interfaceCode := ix.permissions[code].InterfaceCode
		viewCode := interfaceCode + "." + viewAction
		if viewPermission, exists := ix.permissions[viewCode]; exists && viewPermission.DeprecatedAt == nil {
			if _, granted := desired[viewCode]; !granted {
				missingView[interfaceCode] = true
			}
		}
	}
	if len(missingView) > 0 {
		return diff, nil, dto.NewError(http.StatusUnprocessableEntity, dto.CodeViewRequired, "Toda interfaz con permisos necesita el permiso de ver", map[string]any{"interfaces": sortedKeys(missingView)})
	}

	current, err := s.roleGrants(db, role.ID)
	if err != nil {
		return diff, nil, internal(err)
	}
	for code, scope := range desired {
		have, exists := current[code]
		switch {
		case !exists:
			diff.Added = append(diff.Added, code)
		case have != scope:
			diff.ChangedScope = append(diff.ChangedScope, dto.ScopeChange{Permission: code, From: have, To: scope})
		}
	}
	for code := range current {
		if _, kept := desired[code]; !kept {
			diff.Removed = append(diff.Removed, code)
		}
	}
	sort.Strings(diff.Added)
	sort.Strings(diff.Removed)
	sort.Slice(diff.ChangedScope, func(i, j int) bool { return diff.ChangedScope[i].Permission < diff.ChangedScope[j].Permission })

	all, actorGrants, _, err := s.actorGrants(ctx, actor)
	if err != nil {
		return diff, nil, internal(err)
	}
	if !all {
		offending := []string{}
		for _, code := range diff.Added {
			if !canGrant(all, actorGrants, code, desired[code]) {
				offending = append(offending, code)
			}
		}
		for _, change := range diff.ChangedScope {
			if scopeRank[change.To] > scopeRank[change.From] && !canGrant(all, actorGrants, change.Permission, change.To) {
				offending = append(offending, change.Permission)
			}
		}
		if len(offending) > 0 {
			sort.Strings(offending)
			return diff, nil, dto.NewError(http.StatusUnprocessableEntity, dto.CodePrivilegeEscalation, "No puedes conceder permisos que tú no tienes", map[string]any{"permissions": offending})
		}
	}

	if !role.IsTemplate {
		var affected int64
		if err := db.Table("users").Where("tenant_id = ? AND role_id = ?", actor.TenantID, role.ID).Count(&affected).Error; err != nil {
			return diff, nil, internal(err)
		}
		diff.AffectedUsers = int(affected)
	}
	return diff, desired, nil
}

func (s *roleService) PreviewPermissions(ctx context.Context, actor dto.Actor, id uuid.UUID, req dto.PermissionsRequest) (dto.PermissionsDiff, *dto.Error) {
	db := s.platformDB(ctx)
	role, apiErr := s.loadManaged(ctx, db, actor, id)
	if apiErr != nil {
		return dto.PermissionsDiff{}, apiErr
	}
	diff, _, apiErr := s.computeDiff(ctx, db, actor, role, req)
	return diff, apiErr
}

func (s *roleService) ReplacePermissions(ctx context.Context, actor dto.Actor, id uuid.UUID, req dto.PermissionsRequest) (dto.PermissionsDiff, *dto.Error) {
	db := s.platformDB(ctx)
	var result dto.PermissionsDiff

	err := db.Transaction(func(tx *gorm.DB) error {
		var locked entities.IamRole
		found := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Limit(1).Find(&locked)
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected == 0 {
			return dto.NotFound("Rol no encontrado")
		}
		role, apiErr := s.loadManaged(ctx, tx, actor, id)
		if apiErr != nil {
			return apiErr
		}
		diff, desired, apiErr := s.computeDiff(ctx, tx, actor, role, req)
		if apiErr != nil {
			return apiErr
		}

		if len(diff.Removed) > 0 {
			if err := tx.Where("role_id = ? AND permission_code IN ?", role.ID, diff.Removed).Delete(&entities.IamRolePermission{}).Error; err != nil {
				return err
			}
		}
		for _, code := range diff.Added {
			if err := tx.Create(&entities.IamRolePermission{RoleID: role.ID, PermissionCode: code, Scope: desired[code]}).Error; err != nil {
				return err
			}
		}
		for _, change := range diff.ChangedScope {
			if err := tx.Model(&entities.IamRolePermission{}).Where("role_id = ? AND permission_code = ?", role.ID, change.Permission).Update("scope", change.To).Error; err != nil {
				return err
			}
		}
		now := nowMicro()
		if err := tx.Model(&entities.IamRole{}).Where("id = ?", role.ID).Update("updated_at", now).Error; err != nil {
			return err
		}
		if !actor.IsPlatform && !role.IsTemplate {
			if apiErr := s.ensureAdminRemains(tx, actor.TenantID); apiErr != nil {
				return apiErr
			}
		}
		diff.Version = versionOf(now)
		result = diff

		summary := fmt.Sprintf("Cambió los permisos de «%s»: +%d, −%d, alcance %d", role.Name, len(diff.Added), len(diff.Removed), len(diff.ChangedScope))
		return recordAudit(tx, actor, role.TenantID, entities.IamAuditEntityRolePermissions, role.ID.String(), summary,
			map[string]any{"removed": diff.Removed}, map[string]any{"added": diff.Added, "changed_scope": diff.ChangedScope})
	})
	if err != nil {
		return dto.PermissionsDiff{}, asAPIError(err)
	}
	return result, nil
}

func (s *roleService) Delete(ctx context.Context, actor dto.Actor, id uuid.UUID, reassignTo *uuid.UUID) *dto.Error {
	db := s.platformDB(ctx)
	role, apiErr := s.loadManaged(ctx, db, actor, id)
	if apiErr != nil {
		return apiErr
	}
	if role.IsDefault {
		return dto.NewError(http.StatusConflict, dto.CodeDefaultRoleRequired, "Elige otro rol por defecto antes de borrar este", nil)
	}
	if apiErr := s.forbidSelf(ctx, actor, role); apiErr != nil {
		return apiErr
	}

	var users int64
	if !role.IsTemplate {
		if err := db.Table("users").Where("tenant_id = ? AND role_id = ?", actor.TenantID, role.ID).Count(&users).Error; err != nil {
			return internal(err)
		}
	}
	if users > 0 {
		if reassignTo == nil {
			return dto.NewError(http.StatusConflict, dto.CodeRoleInUse, "El rol tiene usuarios asignados: elige a qué rol pasarlos", map[string]any{"users": users})
		}
		if *reassignTo == role.ID {
			return dto.Invalid("El rol de destino debe ser distinto")
		}
		if apiErr := s.checkAssignable(ctx, db, actor, *reassignTo); apiErr != nil {
			return apiErr
		}
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		if users > 0 {
			if err := tx.Table("users").Where("tenant_id = ? AND role_id = ?", actor.TenantID, role.ID).Update("role_id", *reassignTo).Error; err != nil {
				return err
			}
		}
		if err := tx.Delete(&entities.IamRole{}, "id = ?", role.ID).Error; err != nil {
			return err
		}
		if !actor.IsPlatform && !role.IsTemplate {
			if apiErr := s.ensureAdminRemains(tx, actor.TenantID); apiErr != nil {
				return apiErr
			}
		}
		return recordAudit(tx, actor, role.TenantID, entities.IamAuditEntityRole, role.ID.String(), "Borró el rol «"+role.Name+"»",
			map[string]any{"name": role.Name, "users": users}, map[string]any{"reassigned_to": reassignTo})
	})
	if err != nil {
		return asAPIError(err)
	}
	return nil
}

// checkAssignable valida que el actor pueda asignar un rol: del mismo tenant, activo, no de plataforma ni plantilla, y sin darle más de lo que el actor tiene.
func (s *roleService) checkAssignable(ctx context.Context, db *gorm.DB, actor dto.Actor, roleID uuid.UUID) *dto.Error {
	return checkAssignable(ctx, &s.base, db, actor, roleID)
}

func checkAssignable(ctx context.Context, b *base, db *gorm.DB, actor dto.Actor, roleID uuid.UUID) *dto.Error {
	var role entities.IamRole
	found := db.Where("id = ?", roleID).Limit(1).Find(&role)
	if found.Error != nil {
		return internal(found.Error)
	}
	if found.RowsAffected == 0 || role.TenantID == nil || *role.TenantID != actor.TenantID {
		return dto.NotFound("Rol no encontrado")
	}
	if role.IsPlatform || role.IsTemplate {
		return dto.NewError(http.StatusForbidden, dto.CodeProtectedRole, "Este rol no se puede asignar", nil)
	}
	if !role.Status {
		return dto.NewError(http.StatusConflict, dto.CodeInactiveRole, "El rol está inactivo", nil)
	}
	all, actorGrants, _, err := b.actorGrants(ctx, actor)
	if err != nil {
		return internal(err)
	}
	if all {
		return nil
	}
	target, err := b.roleGrants(db, role.ID)
	if err != nil {
		return internal(err)
	}
	offending := []string{}
	for code, scope := range target {
		if !canGrant(all, actorGrants, code, scope) {
			offending = append(offending, code)
		}
	}
	if len(offending) > 0 {
		sort.Strings(offending)
		return dto.NewError(http.StatusUnprocessableEntity, dto.CodePrivilegeEscalation, "Ese rol tiene permisos que tú no tienes", map[string]any{"permissions": offending})
	}
	return nil
}

// asAPIError devuelve el error de negocio si lo hay; cualquier otro se informa como error interno.
func asAPIError(err error) *dto.Error {
	if apiErr, ok := err.(*dto.Error); ok {
		return apiErr
	}
	return internal(err)
}
