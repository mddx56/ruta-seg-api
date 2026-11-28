package service

import (
	"context"
	"net/http"
	"sort"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

type UserRoleService interface {
	ChangeRole(ctx context.Context, actor dto.Actor, userID, roleID uuid.UUID) *dto.Error
	ChangeRoleBulk(ctx context.Context, actor dto.Actor, req dto.BulkUserRoleRequest) *dto.Error
	Preview(ctx context.Context, actor dto.Actor, userID, roleID uuid.UUID) (dto.UserRolePreview, *dto.Error)
}

type userRoleService struct {
	base
}

func NewUserRoleService(injector *do.Injector) (UserRoleService, error) {
	return &userRoleService{base{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}}, nil
}

type userRow struct {
	ID     uuid.UUID
	Name   string
	RoleID *uuid.UUID
}

func (s *userRoleService) loadUsers(db *gorm.DB, actor dto.Actor, ids []uuid.UUID) ([]userRow, *dto.Error) {
	var rows []userRow
	if err := db.Table("users").Select("id, name, role_id").Where("tenant_id = ? AND id IN ?", actor.TenantID, ids).Scan(&rows).Error; err != nil {
		return nil, internal(err)
	}
	if len(rows) != len(ids) {
		return nil, dto.NotFound("Alguno de los usuarios no existe en esta empresa")
	}
	for _, row := range rows {
		if row.ID == actor.UserID {
			return nil, dto.NewError(http.StatusForbidden, dto.CodeSelfModification, "No puedes cambiar tu propio rol", nil)
		}
	}
	return rows, nil
}

func (s *userRoleService) roleName(db *gorm.DB, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	var name string
	db.Model(&entities.IamRole{}).Select("name").Where("id = ?", *id).Limit(1).Scan(&name)
	return name
}

func (s *userRoleService) apply(ctx context.Context, actor dto.Actor, ids []uuid.UUID, roleID uuid.UUID) *dto.Error {
	db := s.platformDB(ctx)
	if apiErr := checkAssignable(ctx, &s.base, db, actor, roleID); apiErr != nil {
		return apiErr
	}
	rows, apiErr := s.loadUsers(db, actor, ids)
	if apiErr != nil {
		return apiErr
	}
	targetName := s.roleName(db, &roleID)

	err := db.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			if err := tx.Table("users").Where("id = ? AND tenant_id = ?", row.ID, actor.TenantID).Update("role_id", roleID).Error; err != nil {
				return err
			}
			tenantID := actor.TenantID
			before := map[string]any{"role": s.roleName(tx, row.RoleID)}
			if err := recordAudit(tx, actor, &tenantID, entities.IamAuditEntityUserRole, row.ID.String(),
				"Cambió el rol de «"+row.Name+"» a «"+targetName+"»", before, map[string]any{"role": targetName, "role_id": roleID.String()}); err != nil {
				return err
			}
		}
		if !actor.IsPlatform {
			if apiErr := s.ensureAdminRemains(tx, actor.TenantID); apiErr != nil {
				return apiErr
			}
		}
		return nil
	})
	if err != nil {
		return asAPIError(err)
	}
	return nil
}

func (s *userRoleService) ChangeRole(ctx context.Context, actor dto.Actor, userID, roleID uuid.UUID) *dto.Error {
	return s.apply(ctx, actor, []uuid.UUID{userID}, roleID)
}

func (s *userRoleService) ChangeRoleBulk(ctx context.Context, actor dto.Actor, req dto.BulkUserRoleRequest) *dto.Error {
	if len(req.UserIDs) > dto.MaxBulkUsers {
		return dto.Invalid("Máximo 200 usuarios por operación")
	}
	unique := map[uuid.UUID]bool{}
	ids := make([]uuid.UUID, 0, len(req.UserIDs))
	for _, id := range req.UserIDs {
		if !unique[id] {
			unique[id] = true
			ids = append(ids, id)
		}
	}
	return s.apply(ctx, actor, ids, req.RoleID)
}

func (s *userRoleService) Preview(ctx context.Context, actor dto.Actor, userID, roleID uuid.UUID) (dto.UserRolePreview, *dto.Error) {
	db := s.platformDB(ctx)
	if apiErr := checkAssignable(ctx, &s.base, db, actor, roleID); apiErr != nil {
		return dto.UserRolePreview{}, apiErr
	}
	rows, apiErr := s.loadUsers(db, actor, []uuid.UUID{userID})
	if apiErr != nil {
		return dto.UserRolePreview{}, apiErr
	}
	current := grantMap{}
	if rows[0].RoleID != nil {
		grants, err := s.roleGrants(db, *rows[0].RoleID)
		if err != nil {
			return dto.UserRolePreview{}, internal(err)
		}
		current = grants
	}
	target, err := s.roleGrants(db, roleID)
	if err != nil {
		return dto.UserRolePreview{}, internal(err)
	}
	preview := dto.UserRolePreview{UserID: userID, FromRole: s.roleName(db, rows[0].RoleID), ToRole: s.roleName(db, &roleID), Added: []string{}, Removed: []string{}}
	for code := range target {
		if _, had := current[code]; !had {
			preview.Added = append(preview.Added, code)
		}
	}
	for code := range current {
		if _, keeps := target[code]; !keeps {
			preview.Removed = append(preview.Removed, code)
		}
	}
	sort.Strings(preview.Added)
	sort.Strings(preview.Removed)
	return preview, nil
}
