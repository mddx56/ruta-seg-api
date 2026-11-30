package controller

import (
	"errors"
	"net/http"

	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AlarmRuleController interface {
	Create(ctx *gin.Context)
	Update(ctx *gin.Context)
	Delete(ctx *gin.Context)
	ToggleActive(ctx *gin.Context)
	FindAll(ctx *gin.Context)
	FindByID(ctx *gin.Context)
	ListRuleTypes(ctx *gin.Context)
}

type alarmRuleController struct {
	service service.AlarmRuleService
}

func NewAlarmRuleController(s service.AlarmRuleService) AlarmRuleController {
	return &alarmRuleController{service: s}
}

func respondError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, dto.ErrInvalidRule):
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("Solicitud Inválida", err.Error(), nil))
	case errors.Is(err, dto.ErrRuleNotFound):
		ctx.JSON(http.StatusNotFound, utils.BuildResponseFailed("No encontrada", err.Error(), nil))
	default:
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed("Error Interno", err.Error(), nil))
	}
}

func requireActor(ctx *gin.Context) (actor.Actor, bool) {
	who, ok := actor.FromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, utils.BuildResponseFailed("No autorizado", "Tu sesión no es válida. Vuelve a iniciar sesión.", nil))
	}
	return who, ok
}

func parseID(ctx *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("ID inválido", err.Error(), nil))
		return uuid.Nil, false
	}
	return id, true
}

// CreateAlarmRule godoc
// @Summary      Crear una regla de notificación
// @Description  Regla para un tipo con regla (exceso de velocidad, entrada o salida de geocerca, fuera de horario)
// @Tags         alarm-rules
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        rule  body  dto.AlarmRuleRequest  true  "Regla"
// @Success      201   {object}  utils.Response{data=dto.AlarmRuleResponse}
// @Failure      400   {object}  utils.Response
// @Router       /api/alarm_rules [post]
func (c *alarmRuleController) Create(ctx *gin.Context) {
	var req dto.AlarmRuleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("Solicitud Inválida", err.Error(), nil))
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	res, err := c.service.Create(ctx.Request.Context(), req, who)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MESSAGE_CREATED, res))
}

// UpdateAlarmRule godoc
// @Summary      Actualizar una regla
// @Tags         alarm-rules
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path  string                true  "Rule ID"
// @Param        rule  body  dto.AlarmRuleRequest  true  "Regla"
// @Success      200   {object}  utils.Response{data=dto.AlarmRuleResponse}
// @Router       /api/alarm_rules/{id} [put]
func (c *alarmRuleController) Update(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}
	var req dto.AlarmRuleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("Solicitud Inválida", err.Error(), nil))
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	res, err := c.service.Update(ctx.Request.Context(), id, req, who)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, res))
}

// DeleteAlarmRule godoc
// @Summary      Eliminar una regla
// @Tags         alarm-rules
// @Produce      json
// @Security     BearerAuth
// @Param        id   path  string  true  "Rule ID"
// @Success      200  {object}  utils.Response
// @Router       /api/alarm_rules/{id} [delete]
func (c *alarmRuleController) Delete(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	if err := c.service.Delete(ctx.Request.Context(), id, who); err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_DELETED, nil))
}

// ToggleAlarmRule godoc
// @Summary      Activar o pausar una regla
// @Tags         alarm-rules
// @Produce      json
// @Security     BearerAuth
// @Param        id   path  string  true  "Rule ID"
// @Success      200  {object}  utils.Response{data=dto.AlarmRuleResponse}
// @Router       /api/alarm_rules/{id}/status [patch]
func (c *alarmRuleController) ToggleActive(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	res, err := c.service.ToggleActive(ctx.Request.Context(), id, who)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, res))
}

// FindAllAlarmRules godoc
// @Summary      Listar reglas (el usuario común ve solo las suyas)
// @Tags         alarm-rules
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  utils.Response{data=[]dto.AlarmRuleResponse}
// @Router       /api/alarm_rules [get]
func (c *alarmRuleController) FindAll(ctx *gin.Context) {
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	res, err := c.service.FindAll(ctx.Request.Context(), who)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

// FindAlarmRuleByID godoc
// @Summary      Obtener una regla
// @Tags         alarm-rules
// @Produce      json
// @Security     BearerAuth
// @Param        id   path  string  true  "Rule ID"
// @Success      200  {object}  utils.Response{data=dto.AlarmRuleResponse}
// @Router       /api/alarm_rules/{id} [get]
func (c *alarmRuleController) FindByID(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	res, err := c.service.FindByID(ctx.Request.Context(), id, who)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

// ListRuleTypes godoc
// @Summary      Tipos de notificación que admiten reglas
// @Tags         alarm-rules
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  utils.Response{data=[]dto.RuleTypeResponse}
// @Router       /api/alarm_rules/types [get]
func (c *alarmRuleController) ListRuleTypes(ctx *gin.Context) {
	res, err := c.service.ListRuleTypes(ctx.Request.Context())
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}
