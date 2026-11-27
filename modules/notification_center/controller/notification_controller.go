package controller

import (
	"errors"
	"net/http"

	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
)

type NotificationCenterController interface {
	FindAllMine(ctx *gin.Context)
	CountUnread(ctx *gin.Context)
	MarkRead(ctx *gin.Context)
	MarkAllRead(ctx *gin.Context)
	FindMyPreferences(ctx *gin.Context)
	UpdateMyPreferences(ctx *gin.Context)
}

type notificationController struct {
	service service.NotificationCenterService
}

func NewNotificationCenterController(injector *do.Injector) (NotificationCenterController, error) {
	svc := do.MustInvoke[service.NotificationCenterService](injector)
	return &notificationController{service: svc}, nil
}

func currentUserID(ctx *gin.Context) (uuid.UUID, bool) {
	userID, err := uuid.Parse(ctx.GetString("user_id"))
	if err != nil {
		ctx.JSON(http.StatusUnauthorized, utils.BuildResponseFailed("No autorizado", "user_id inválido en el token", nil))
		return uuid.Nil, false
	}
	return userID, true
}

// respondError: errores de negocio son 400/404; el resto, 500.
func respondError(ctx *gin.Context, err error) {
	status := http.StatusInternalServerError
	message := dto.MESSAGE_INTERNAL_SERVER_ERROR
	switch {
	case errors.Is(err, dto.ErrNotificationNotFound), errors.Is(err, dto.ErrNotificationTypeNotFound):
		status, message = http.StatusNotFound, dto.MESSAGE_FAILED_BAD_REQUEST
	case errors.Is(err, dto.ErrNotificationTypeInactive),
		errors.Is(err, dto.ErrMandatoryNotification),
		errors.Is(err, dto.ErrDuplicateNotificationCode),
		errors.Is(err, dto.ErrInvalidDateFilter),
		errors.Is(err, dto.ErrInvalidNotificationCode):
		status, message = http.StatusBadRequest, dto.MESSAGE_FAILED_BAD_REQUEST
	}
	ctx.JSON(status, utils.BuildResponseFailed(message, err.Error(), nil))
}

// FindAllMine godoc
// @Summary      Mis notificaciones
// @Description  Bandeja del usuario autenticado, paginada y filtrable
// @Tags         notification-center
// @Produce      json
// @Param        unread      query  bool    false  "true: no leídas, false: leídas"
// @Param        level       query  string  false  "info | warning | critical"
// @Param        type        query  string  false  "code del tipo (ej. POWER_DISCONNECTED)"
// @Param        vehicle_id  query  string  false  "UUID del vehículo"
// @Param        from        query  string  false  "Desde (YYYY-MM-DD o RFC3339)"
// @Param        to          query  string  false  "Hasta (YYYY-MM-DD incluye el día, o RFC3339)"
// @Param        page        query  int     false  "Página (default 1)"
// @Param        per_page    query  int     false  "Tamaño de página (default 20, máx 100)"
// @Success      200  {object}  utils.Response
// @Router       /api/notification-center [get]
func (c *notificationController) FindAllMine(ctx *gin.Context) {
	var filter dto.NotificationFilter
	if err := ctx.ShouldBindQuery(&filter); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, err.Error(), nil))
		return
	}
	userID, ok := currentUserID(ctx)
	if !ok {
		return
	}
	res, err := c.service.FindMine(ctx.Request.Context(), userID, filter)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

// CountUnread godoc
// @Summary      Cantidad de notificaciones no leídas
// @Tags         notification-center
// @Produce      json
// @Success      200  {object}  utils.Response
// @Router       /api/notification-center/unread-count [get]
func (c *notificationController) CountUnread(ctx *gin.Context) {
	userID, ok := currentUserID(ctx)
	if !ok {
		return
	}
	count, err := c.service.CountUnread(ctx.Request.Context(), userID)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, dto.UnreadCountResponse{Unread: count}))
}

// MarkRead godoc
// @Summary      Marcar una notificación como leída
// @Tags         notification-center
// @Produce      json
// @Param        id   path      string  true  "Notification ID"
// @Success      200  {object}  utils.Response
// @Failure      404  {object}  utils.Response
// @Router       /api/notification-center/{id}/read [patch]
func (c *notificationController) MarkRead(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, err.Error(), nil))
		return
	}
	userID, ok := currentUserID(ctx)
	if !ok {
		return
	}
	if err := c.service.MarkRead(ctx.Request.Context(), id, userID); err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, nil))
}

// MarkAllRead godoc
// @Summary      Marcar todas mis notificaciones como leídas
// @Tags         notification-center
// @Produce      json
// @Success      200  {object}  utils.Response
// @Router       /api/notification-center/read-all [patch]
func (c *notificationController) MarkAllRead(ctx *gin.Context) {
	userID, ok := currentUserID(ctx)
	if !ok {
		return
	}
	updated, err := c.service.MarkAllRead(ctx.Request.Context(), userID)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, gin.H{"updated": updated}))
}

// FindMyPreferences godoc
// @Summary      Mis preferencias de notificación
// @Description  Todos los tipos activos con el valor efectivo para el usuario (su elección o el default del tipo)
// @Tags         notification-center
// @Produce      json
// @Success      200  {object}  utils.Response
// @Router       /api/notification-center/preferences [get]
func (c *notificationController) FindMyPreferences(ctx *gin.Context) {
	userID, ok := currentUserID(ctx)
	if !ok {
		return
	}
	res, err := c.service.FindMyPreferences(ctx.Request.Context(), userID)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

// UpdateMyPreferences godoc
// @Summary      Actualizar mis preferencias de notificación
// @Description  Activa o desactiva tipos; los obligatorios no se pueden desactivar
// @Tags         notification-center
// @Accept       json
// @Produce      json
// @Param        body  body      dto.UpdatePreferencesRequest  true  "Preferencias"
// @Success      200   {object}  utils.Response
// @Failure      400   {object}  utils.Response
// @Router       /api/notification-center/preferences [put]
func (c *notificationController) UpdateMyPreferences(ctx *gin.Context) {
	var req dto.UpdatePreferencesRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, err.Error(), nil))
		return
	}
	userID, ok := currentUserID(ctx)
	if !ok {
		return
	}
	res, err := c.service.UpdateMyPreferences(ctx.Request.Context(), userID, req)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, res))
}
