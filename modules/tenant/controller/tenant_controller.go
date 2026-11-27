package controller

import (
	"net/http"

	"github.com/Caknoooo/go-gin-clean-starter/modules/tenant/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
)

type TenantController interface {
	GetPublic(ctx *gin.Context)
	List(ctx *gin.Context)
	Create(ctx *gin.Context)
	Update(ctx *gin.Context)
	ChangeStatus(ctx *gin.Context)
}

type tenantController struct {
	service service.TenantService
}

func NewTenantController(injector *do.Injector) (TenantController, error) {
	return &tenantController{service: do.MustInvoke[service.TenantService](injector)}, nil
}

// GetPublic godoc
// @Summary      Tenant del request (branding y reglas)
// @Description  Resuelto por X-Tenant, Origin/Host o tenant por defecto. No requiere sesión.
// @Tags         Tenants
// @Produce      json
// @Param        X-Tenant header string false "Slug del tenant"
// @Success      200 {object} utils.Response{data=dto.PublicTenantResponse}
// @Router       /api/tenant/public [get]
func (c *tenantController) GetPublic(ctx *gin.Context) {
	current, err := c.service.Current(ctx.Request.Context())
	if err != nil {
		ctx.JSON(http.StatusNotFound, utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_TENANT, err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS_GET_TENANT, dto.PublicTenantResponse{
		Slug:     current.Slug,
		Name:     current.Name,
		Settings: current.Settings,
	}))
}

// List godoc
// @Summary      Listar tenants (super_admin)
// @Tags         Tenants
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} utils.Response{data=[]dto.TenantResponse}
// @Router       /api/tenants [get]
func (c *tenantController) List(ctx *gin.Context) {
	result, err := c.service.List(ctx.Request.Context())
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_TENANT, err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS_LIST_TENANTS, result))
}

// Create godoc
// @Summary      Crear tenant (super_admin)
// @Tags         Tenants
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body dto.TenantCreateRequest true "Datos del tenant"
// @Success      200 {object} utils.Response{data=dto.TenantResponse}
// @Router       /api/tenants [post]
func (c *tenantController) Create(ctx *gin.Context) {
	var req dto.TenantCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.AbortWithStatusJSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_CREATE_TENANT, err.Error(), nil))
		return
	}
	result, err := c.service.Create(ctx.Request.Context(), req)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_CREATE_TENANT, err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS_CREATE_TENANT, result))
}

// Update godoc
// @Summary      Actualizar tenant: nombre, dominios, API key, reglas (super_admin)
// @Tags         Tenants
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "ID del tenant"
// @Param        request body dto.TenantUpdateRequest true "Campos a actualizar"
// @Success      200 {object} utils.Response{data=dto.TenantResponse}
// @Router       /api/tenants/{id} [put]
func (c *tenantController) Update(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.AbortWithStatusJSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_UPDATE_TENANT, "ID inválido", nil))
		return
	}
	var req dto.TenantUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.AbortWithStatusJSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_UPDATE_TENANT, err.Error(), nil))
		return
	}
	result, err := c.service.Update(ctx.Request.Context(), id, req)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_UPDATE_TENANT, err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS_UPDATE_TENANT, result))
}

// ChangeStatus godoc
// @Summary      Habilitar o deshabilitar tenant (super_admin)
// @Tags         Tenants
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "ID del tenant"
// @Success      200 {object} utils.Response{data=dto.TenantResponse}
// @Router       /api/tenants/{id}/status [patch]
func (c *tenantController) ChangeStatus(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.AbortWithStatusJSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_UPDATE_TENANT, "ID inválido", nil))
		return
	}
	result, err := c.service.ChangeStatus(ctx.Request.Context(), id)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_UPDATE_TENANT, err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS_UPDATE_TENANT, result))
}
