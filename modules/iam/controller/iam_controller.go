package controller

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
)

const (
	paramID         = "id"
	paramCode       = "code"
	queryReassignTo = "reassign_to_role_id"
	defaultClient   = "web"
	dateLayout      = "2006-01-02"
)

type IamController interface {
	ListRoles(ctx *gin.Context)
	ListTemplates(ctx *gin.Context)
	GetRole(ctx *gin.Context)
	CreateRole(ctx *gin.Context)
	CreateTemplate(ctx *gin.Context)
	CopyRole(ctx *gin.Context)
	UpdateRole(ctx *gin.Context)
	SetDefaultRole(ctx *gin.Context)
	PreviewRolePermissions(ctx *gin.Context)
	ReplaceRolePermissions(ctx *gin.Context)
	DeleteRole(ctx *gin.Context)
	RoleUsers(ctx *gin.Context)

	ChangeUserRole(ctx *gin.Context)
	ChangeUserRoleBulk(ctx *gin.Context)
	PreviewUserRole(ctx *gin.Context)

	Catalog(ctx *gin.Context)
	PlatformCatalog(ctx *gin.Context)
	UpdateCatalogModule(ctx *gin.Context)
	UpdateCatalogInterface(ctx *gin.Context)
	ReorderCatalog(ctx *gin.Context)
	SyncCatalog(ctx *gin.Context)
	CreateCatalogModule(ctx *gin.Context)
	CreateCatalogInterface(ctx *gin.Context)
	AddCatalogAction(ctx *gin.Context)
	RemoveCatalogAction(ctx *gin.Context)

	GetTenantAccess(ctx *gin.Context)
	UpdateTenantAccess(ctx *gin.Context)
	CopyTenantAccess(ctx *gin.Context)

	Audit(ctx *gin.Context)
	PlatformAudit(ctx *gin.Context)
	Simulate(ctx *gin.Context)
}

type iamController struct {
	roles     service.RoleService
	userRoles service.UserRoleService
	access    service.TenantAccessService
	catalog   service.CatalogService
	audit     service.AuditService
	simulator service.SimulatorService
}

func NewIamController(injector *do.Injector) (IamController, error) {
	return &iamController{
		roles:     do.MustInvoke[service.RoleService](injector),
		userRoles: do.MustInvoke[service.UserRoleService](injector),
		access:    do.MustInvoke[service.TenantAccessService](injector),
		catalog:   do.MustInvoke[service.CatalogService](injector),
		audit:     do.MustInvoke[service.AuditService](injector),
		simulator: do.MustInvoke[service.SimulatorService](injector),
	}, nil
}

func fail(ctx *gin.Context, apiErr *dto.Error) {
	ctx.AbortWithStatusJSON(apiErr.Status, gin.H{"status": false, "message": apiErr.Message, "code": apiErr.Code, "details": apiErr.Details})
}

func ok(ctx *gin.Context, data any) {
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MessageSuccess, data))
}

func actorOf(ctx *gin.Context) (dto.Actor, bool) {
	userID, err := uuid.Parse(ctx.GetString("user_id"))
	if err != nil {
		fail(ctx, dto.NewError(http.StatusUnauthorized, dto.CodeInvalidRequest, "Sesión inválida", nil))
		return dto.Actor{}, false
	}
	tenantID, found := tenant.FromContext(ctx.Request.Context())
	if !found {
		fail(ctx, dto.NewError(http.StatusBadRequest, dto.CodeInvalidRequest, "No se pudo determinar la empresa", nil))
		return dto.Actor{}, false
	}
	return dto.Actor{UserID: userID, TenantID: tenantID, IsPlatform: middlewares.IsSuperAdmin(ctx.GetString("role"))}, true
}

func idParam(ctx *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(ctx.Param(name))
	if err != nil {
		fail(ctx, dto.Invalid("Identificador inválido"))
		return uuid.Nil, false
	}
	return id, true
}

func bind(ctx *gin.Context, target any) bool {
	if err := ctx.ShouldBindJSON(target); err != nil {
		fail(ctx, dto.Invalid(err.Error()))
		return false
	}
	return true
}

func (c *iamController) ListRoles(ctx *gin.Context) {
	actor, valid := actorOf(ctx)
	if !valid {
		return
	}
	result, apiErr := c.roles.List(ctx.Request.Context(), actor, false, dto.RoleFilter{Query: ctx.Query("q"), Status: ctx.Query("status")})
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) ListTemplates(ctx *gin.Context) {
	actor, valid := actorOf(ctx)
	if !valid {
		return
	}
	result, apiErr := c.roles.List(ctx.Request.Context(), actor, true, dto.RoleFilter{Query: ctx.Query("q"), Status: ctx.Query("status")})
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) GetRole(ctx *gin.Context) {
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID {
		return
	}
	result, apiErr := c.roles.Get(ctx.Request.Context(), actor, id)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) create(ctx *gin.Context, template bool) {
	var req dto.RoleCreateRequest
	actor, valid := actorOf(ctx)
	if !valid || !bind(ctx, &req) {
		return
	}
	result, apiErr := c.roles.Create(ctx.Request.Context(), actor, template, req)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MessageSuccess, result))
}

func (c *iamController) CreateRole(ctx *gin.Context)     { c.create(ctx, false) }
func (c *iamController) CreateTemplate(ctx *gin.Context) { c.create(ctx, true) }

func (c *iamController) CopyRole(ctx *gin.Context) {
	var req dto.RoleCopyRequest
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID || !bind(ctx, &req) {
		return
	}
	result, apiErr := c.roles.Copy(ctx.Request.Context(), actor, id, req)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MessageSuccess, result))
}

func (c *iamController) UpdateRole(ctx *gin.Context) {
	var req dto.RoleUpdateRequest
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID || !bind(ctx, &req) {
		return
	}
	result, apiErr := c.roles.Update(ctx.Request.Context(), actor, id, req)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) SetDefaultRole(ctx *gin.Context) {
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID {
		return
	}
	if apiErr := c.roles.SetDefault(ctx.Request.Context(), actor, id); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, nil)
}

func (c *iamController) PreviewRolePermissions(ctx *gin.Context) {
	var req dto.PermissionsRequest
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID || !bind(ctx, &req) {
		return
	}
	result, apiErr := c.roles.PreviewPermissions(ctx.Request.Context(), actor, id, req)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) ReplaceRolePermissions(ctx *gin.Context) {
	var req dto.PermissionsRequest
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID || !bind(ctx, &req) {
		return
	}
	result, apiErr := c.roles.ReplacePermissions(ctx.Request.Context(), actor, id, req)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) DeleteRole(ctx *gin.Context) {
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID {
		return
	}
	var reassignTo *uuid.UUID
	if raw := ctx.Query(queryReassignTo); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			fail(ctx, dto.Invalid("reassign_to_role_id inválido"))
			return
		}
		reassignTo = &parsed
	}
	if apiErr := c.roles.Delete(ctx.Request.Context(), actor, id, reassignTo); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, nil)
}

func (c *iamController) RoleUsers(ctx *gin.Context) {
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID {
		return
	}
	result, apiErr := c.roles.Users(ctx.Request.Context(), actor, id)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) ChangeUserRole(ctx *gin.Context) {
	var req dto.UserRoleRequest
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID || !bind(ctx, &req) {
		return
	}
	if apiErr := c.userRoles.ChangeRole(ctx.Request.Context(), actor, id, req.RoleID); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, nil)
}

func (c *iamController) ChangeUserRoleBulk(ctx *gin.Context) {
	var req dto.BulkUserRoleRequest
	actor, valid := actorOf(ctx)
	if !valid || !bind(ctx, &req) {
		return
	}
	if apiErr := c.userRoles.ChangeRoleBulk(ctx.Request.Context(), actor, req); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, nil)
}

func (c *iamController) PreviewUserRole(ctx *gin.Context) {
	var req dto.UserRoleRequest
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID || !bind(ctx, &req) {
		return
	}
	result, apiErr := c.userRoles.Preview(ctx.Request.Context(), actor, id, req.RoleID)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) catalogFor(ctx *gin.Context, platformView bool) {
	actor, valid := actorOf(ctx)
	if !valid {
		return
	}
	result, apiErr := c.catalog.Tree(ctx.Request.Context(), actor, ctx.Query("client"), platformView)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) Catalog(ctx *gin.Context)         { c.catalogFor(ctx, false) }
func (c *iamController) PlatformCatalog(ctx *gin.Context) { c.catalogFor(ctx, true) }

func (c *iamController) UpdateCatalogModule(ctx *gin.Context) {
	var req dto.CatalogModuleUpdate
	actor, valid := actorOf(ctx)
	if !valid || !bind(ctx, &req) {
		return
	}
	if apiErr := c.catalog.UpdateModule(ctx.Request.Context(), actor, ctx.Param(paramCode), req); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, nil)
}

func (c *iamController) UpdateCatalogInterface(ctx *gin.Context) {
	var req dto.CatalogInterfaceUpdate
	actor, valid := actorOf(ctx)
	if !valid || !bind(ctx, &req) {
		return
	}
	if apiErr := c.catalog.UpdateInterface(ctx.Request.Context(), actor, ctx.Param(paramCode), req); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, nil)
}

func (c *iamController) ReorderCatalog(ctx *gin.Context) {
	var req dto.CatalogOrderRequest
	actor, valid := actorOf(ctx)
	if !valid || !bind(ctx, &req) {
		return
	}
	if apiErr := c.catalog.Reorder(ctx.Request.Context(), actor, req); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, nil)
}

func (c *iamController) CreateCatalogModule(ctx *gin.Context) {
	var req dto.CatalogModuleCreate
	actor, valid := actorOf(ctx)
	if !valid || !bind(ctx, &req) {
		return
	}
	if apiErr := c.catalog.CreateModule(ctx.Request.Context(), actor, req); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MessageSuccess, nil))
}

func (c *iamController) CreateCatalogInterface(ctx *gin.Context) {
	var req dto.CatalogInterfaceCreate
	actor, valid := actorOf(ctx)
	if !valid || !bind(ctx, &req) {
		return
	}
	if apiErr := c.catalog.CreateInterface(ctx.Request.Context(), actor, req); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MessageSuccess, nil))
}

func (c *iamController) AddCatalogAction(ctx *gin.Context) {
	var req dto.CatalogActionInput
	actor, valid := actorOf(ctx)
	if !valid || !bind(ctx, &req) {
		return
	}
	if apiErr := c.catalog.AddAction(ctx.Request.Context(), actor, ctx.Param(paramCode), req); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MessageSuccess, nil))
}

func (c *iamController) RemoveCatalogAction(ctx *gin.Context) {
	actor, valid := actorOf(ctx)
	if !valid {
		return
	}
	if apiErr := c.catalog.RemoveAction(ctx.Request.Context(), actor, ctx.Param(paramCode), ctx.Param("action")); apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, nil)
}

func (c *iamController) SyncCatalog(ctx *gin.Context) {
	actor, valid := actorOf(ctx)
	if !valid {
		return
	}
	result, apiErr := c.catalog.Sync(ctx.Request.Context(), actor)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) GetTenantAccess(ctx *gin.Context) {
	id, valid := idParam(ctx, paramID)
	if !valid {
		return
	}
	result, apiErr := c.access.Get(ctx.Request.Context(), id)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) UpdateTenantAccess(ctx *gin.Context) {
	var req dto.TenantAccessUpdate
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID || !bind(ctx, &req) {
		return
	}
	result, apiErr := c.access.Update(ctx.Request.Context(), actor, id, req)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func (c *iamController) CopyTenantAccess(ctx *gin.Context) {
	var req dto.TenantAccessCopyRequest
	actor, valid := actorOf(ctx)
	id, validID := idParam(ctx, paramID)
	if !valid || !validID || !bind(ctx, &req) {
		return
	}
	result, apiErr := c.access.Copy(ctx.Request.Context(), actor, id, req)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}

func parseDate(raw string, endOfDay bool) *time.Time {
	if raw == "" {
		return nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed
	}
	parsed, err := time.Parse(dateLayout, raw)
	if err != nil {
		return nil
	}
	if endOfDay {
		parsed = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return &parsed
}

func (c *iamController) auditFor(ctx *gin.Context, platformView bool) {
	actor, valid := actorOf(ctx)
	if !valid {
		return
	}
	filter := dto.AuditFilter{Entity: ctx.Query("entity"), From: parseDate(ctx.Query("from"), false), To: parseDate(ctx.Query("to"), true)}
	filter.Page, _ = strconv.Atoi(ctx.Query("page"))
	filter.Limit, _ = strconv.Atoi(ctx.Query("limit"))
	if raw := ctx.Query("actor_id"); raw != "" {
		if parsed, err := uuid.Parse(raw); err == nil {
			filter.ActorID = &parsed
		}
	}
	if platformView {
		if raw := ctx.Query("tenant_id"); raw != "" {
			if parsed, err := uuid.Parse(raw); err == nil {
				filter.TenantID = &parsed
			}
		}
	} else {
		filter.TenantID = &actor.TenantID
	}
	result, err := c.audit.List(ctx.Request.Context(), filter)
	if err != nil {
		fail(ctx, dto.NewError(http.StatusInternalServerError, dto.CodeInvalidRequest, err.Error(), nil))
		return
	}
	ok(ctx, result)
}

func (c *iamController) Audit(ctx *gin.Context)         { c.auditFor(ctx, false) }
func (c *iamController) PlatformAudit(ctx *gin.Context) { c.auditFor(ctx, true) }

func (c *iamController) Simulate(ctx *gin.Context) {
	actor, valid := actorOf(ctx)
	if !valid {
		return
	}
	var userID, roleID *uuid.UUID
	if raw := ctx.Query("user_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			fail(ctx, dto.Invalid("user_id inválido"))
			return
		}
		userID = &parsed
	}
	if raw := ctx.Query("role_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			fail(ctx, dto.Invalid("role_id inválido"))
			return
		}
		roleID = &parsed
	}
	client := ctx.Query("client")
	if client == "" {
		client = defaultClient
	}
	result, apiErr := c.simulator.Simulate(ctx.Request.Context(), actor, userID, roleID, client)
	if apiErr != nil {
		fail(ctx, apiErr)
		return
	}
	ok(ctx, result)
}
