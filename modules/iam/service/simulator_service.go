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

type SimulatorService interface {
	Simulate(ctx context.Context, actor dto.Actor, userID, roleID *uuid.UUID, client string) (dto.SimulationResult, *dto.Error)
}

type simulatorService struct {
	base
}

func NewSimulatorService(injector *do.Injector) (SimulatorService, error) {
	return &simulatorService{base{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}}, nil
}

// Simulate responde "¿qué puede hacer este usuario o rol en este cliente, y por qué no puede lo demás?" sin tocar nada.
func (s *simulatorService) Simulate(ctx context.Context, actor dto.Actor, userID, roleID *uuid.UUID, client string) (dto.SimulationResult, *dto.Error) {
	if (userID == nil) == (roleID == nil) {
		return dto.SimulationResult{}, dto.Invalid("Indica user_id o role_id (uno solo)")
	}
	db := s.platformDB(ctx)
	ix, err := s.loadCatalog(db)
	if err != nil {
		return dto.SimulationResult{}, internal(err)
	}
	if _, ok := ix.clients[client]; !ok {
		return dto.SimulationResult{}, dto.Invalid("Cliente desconocido")
	}

	var subject string
	var role entities.IamRole
	tenantID := actor.TenantID
	if userID != nil {
		var user struct {
			Name   string
			RoleID *uuid.UUID
		}
		found := db.Table("users").Select("name, role_id").Where("id = ? AND tenant_id = ?", *userID, actor.TenantID).Limit(1).Scan(&user)
		if found.Error != nil {
			return dto.SimulationResult{}, internal(found.Error)
		}
		if found.RowsAffected == 0 {
			return dto.SimulationResult{}, dto.NotFound("Usuario no encontrado")
		}
		subject = user.Name
		if user.RoleID == nil {
			return dto.SimulationResult{Subject: subject, Client: client, Permissions: []dto.SimulatedPermission{}}, nil
		}
		roleID = user.RoleID
	}
	found := db.Where("id = ?", *roleID).Limit(1).Find(&role)
	if found.Error != nil {
		return dto.SimulationResult{}, internal(found.Error)
	}
	if found.RowsAffected == 0 || (!role.IsPlatform && !role.IsTemplate && (role.TenantID == nil || *role.TenantID != actor.TenantID)) || (role.IsTemplate && !actor.IsPlatform) {
		return dto.SimulationResult{}, dto.NotFound("Rol no encontrado")
	}
	if role.IsPlatform && !actor.IsPlatform {
		return dto.SimulationResult{}, dto.NewError(http.StatusForbidden, dto.CodeProtectedRole, "Este rol está protegido", nil)
	}
	if subject == "" {
		subject = role.Name
	}

	var access *tenantAccess
	if !role.IsTemplate {
		if access, err = s.loadTenantAccess(db, tenantID); err != nil {
			return dto.SimulationResult{}, internal(err)
		}
	}
	grants, err := s.roleGrants(db, role.ID)
	if err != nil {
		return dto.SimulationResult{}, internal(err)
	}

	result := dto.SimulationResult{Subject: subject, Client: client, AllAccess: role.IsPlatform, Permissions: []dto.SimulatedPermission{}}
	codes := make([]string, 0, len(ix.permissions))
	for code, permission := range ix.permissions {
		if permission.DeprecatedAt == nil && ix.interfaces[permission.InterfaceCode].ClientCode == client {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)

	for _, code := range codes {
		permission := ix.permissions[code]
		item := dto.SimulatedPermission{Permission: code, Label: permission.Label}
		switch scope, granted := grants[code]; {
		case role.IsPlatform:
			item.Granted, item.Scope = true, entities.IamScopeTenant
		case !role.Status:
			item.Reason = ReasonRoleInactive
		case ix.isPlatformPermission(code):
			item.Reason = ReasonPlatformOnly
		default:
			if enabled, reason := ix.interfaceState(access, permission.InterfaceCode); !enabled {
				item.Reason = reason
			} else if !granted {
				item.Reason = ReasonNotGranted
			} else {
				item.Granted, item.Scope = true, scope
			}
		}
		result.Permissions = append(result.Permissions, item)
	}
	return result, nil
}
