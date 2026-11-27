package controller

import (
	"net/http"

	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
)

type NotificationTypeController interface {
	FindAll(ctx *gin.Context)
	Create(ctx *gin.Context)
	Update(ctx *gin.Context)
	ChangeStatus(ctx *gin.Context)
}

type notificationTypeController struct {
	service service.NotificationTypeService
}

func NewNotificationTypeController(injector *do.Injector) (NotificationTypeController, error) {
	return &notificationTypeController{service: do.MustInvoke[service.NotificationTypeService](injector)}, nil
}

// FindAll godoc
// @Summary      Catálogo de tipos de notificación
// @Description  Solo activos; un super_admin puede pedir también los inactivos con include_inactive=true
// @Tags         notification-types
// @Produce      json
// @Param        include_inactive  query  bool  false  "Incluir deshabilitados (solo super_admin)"
// @Success      200  {object}  utils.Response
// @Router       /api/notification-types [get]
func (c *notificationTypeController) FindAll(ctx *gin.Context) {
	includeInactive := ctx.Query("include_inactive") == "true" && middlewares.IsSuperAdmin(ctx.GetString("role"))
	res, err := c.service.FindAll(ctx.Request.Context(), includeInactive)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

// Create godoc
// @Summary      Crear tipo de notificación
// @Tags         notification-types
// @Accept       json
// @Produce      json
// @Param        body  body      dto.NotificationTypeCreateRequest  true  "Tipo"
// @Success      201   {object}  utils.Response
// @Router       /api/notification-types [post]
func (c *notificationTypeController) Create(ctx *gin.Context) {
	var req dto.NotificationTypeCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, err.Error(), nil))
		return
	}
	res, err := c.service.Create(ctx.Request.Context(), req)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MESSAGE_CREATED, res))
}

// Update godoc
// @Summary      Editar tipo de notificación
// @Description  El code no se puede cambiar
// @Tags         notification-types
// @Accept       json
// @Produce      json
// @Param        id    path      string                             true  "ID"
// @Param        body  body      dto.NotificationTypeUpdateRequest  true  "Cambios"
// @Success      200   {object}  utils.Response
// @Router       /api/notification-types/{id} [put]
func (c *notificationTypeController) Update(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, err.Error(), nil))
		return
	}
	var req dto.NotificationTypeUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, err.Error(), nil))
		return
	}
	res, err := c.service.Update(ctx.Request.Context(), id, req)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, res))
}

// ChangeStatus godoc
// @Summary      Habilitar o deshabilitar un tipo de notificación
// @Description  Deshabilitado: nadie lo recibe, sin borrar el historial
// @Tags         notification-types
// @Produce      json
// @Param        id   path      string  true  "ID"
// @Success      200  {object}  utils.Response
// @Router       /api/notification-types/{id}/status [patch]
func (c *notificationTypeController) ChangeStatus(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, err.Error(), nil))
		return
	}
	res, err := c.service.ChangeStatus(ctx.Request.Context(), id)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, res))
}
