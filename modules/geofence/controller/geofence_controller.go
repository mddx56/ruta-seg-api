package controller

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/modules/geofence/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/geofence/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

type GeofenceController interface {
	Create(ctx *gin.Context)
	Update(ctx *gin.Context)
	ChangeStatus(ctx *gin.Context)
	Delete(ctx *gin.Context)
	FindAll(ctx *gin.Context)
	FindByID(ctx *gin.Context)
}

type geofenceController struct {
	service service.GeofenceService
}

func NewGeofenceController(injector *do.Injector) (GeofenceController, error) {
	return &geofenceController{service: do.MustInvoke[service.GeofenceService](injector)}, nil
}

func respondError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, dto.ErrInvalidGeofence):
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, err.Error(), nil))
	case errors.Is(err, dto.ErrNotFound), errors.Is(err, gorm.ErrRecordNotFound):
		ctx.JSON(http.StatusNotFound, utils.BuildResponseFailed(dto.MESSAGE_FAILED_NOT_FOUND, dto.ErrNotFound.Error(), nil))
	case errors.Is(err, dto.ErrNameTaken), errors.Is(err, dto.ErrInUse):
		ctx.JSON(http.StatusConflict, utils.BuildResponseFailed(dto.MESSAGE_FAILED_CONFLICT, err.Error(), nil))
	default:
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed(dto.MESSAGE_INTERNAL_SERVER_ERROR, err.Error(), nil))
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
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, err.Error(), nil))
		return uuid.Nil, false
	}
	return id, true
}

// CreateGeofence godoc
// @Summary      Crear una geocerca
// @Description  Crea una geocerca circular (centro + radio en metros) o poligonal (3 a 500 vértices); PostGIS valida la geometría
// @Tags         geofences
// @Accept       json
// @Produce      json
// @Param        geofence  body      dto.GeofenceCreateRequest  true  "Geofence Create Request"
// @Success      201       {object}  utils.Response
// @Failure      400       {object}  utils.Response
// @Failure      409       {object}  utils.Response
// @Router       /api/geofences [post]
func (c *geofenceController) Create(ctx *gin.Context) {
	var req dto.GeofenceCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, err.Error(), nil))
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

// UpdateGeofence godoc
// @Summary      Actualizar una geocerca
// @Description  Actualiza campos de la geocerca; si cambia la forma, la versión aumenta
// @Tags         geofences
// @Accept       json
// @Produce      json
// @Param        id        path      string                     true  "Geofence ID"
// @Param        geofence  body      dto.GeofenceUpdateRequest  true  "Geofence Update Request"
// @Success      200       {object}  utils.Response
// @Failure      400       {object}  utils.Response
// @Failure      404       {object}  utils.Response
// @Failure      409       {object}  utils.Response
// @Router       /api/geofences/{id} [put]
func (c *geofenceController) Update(ctx *gin.Context) {
	var req dto.GeofenceUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, err.Error(), nil))
		return
	}
	id, ok := parseID(ctx)
	if !ok {
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	req.ID = id

	res, err := c.service.Update(ctx.Request.Context(), req, who)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, res))
}

// ChangeGeofenceStatus godoc
// @Summary      Activar o pausar una geocerca
// @Description  Alterna el estado activo de la geocerca; una pausada sigue visible con include_inactive y puede reactivarse
// @Tags         geofences
// @Produce      json
// @Param        id   path      string  true  "Geofence ID"
// @Success      200  {object}  utils.Response
// @Failure      404  {object}  utils.Response
// @Router       /api/geofences/{id}/status [patch]
func (c *geofenceController) ChangeStatus(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	if err := c.service.ChangeStatus(ctx.Request.Context(), id, who); err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("estado actualizado correctamente", nil))
}

// DeleteGeofence godoc
// @Summary      Eliminar una geocerca
// @Description  Borrado lógico por su dueño o un admin; se rechaza con 409 si una ruta o una regla la usa
// @Tags         geofences
// @Produce      json
// @Param        id   path      string  true  "Geofence ID"
// @Success      200  {object}  utils.Response
// @Failure      404  {object}  utils.Response
// @Failure      409  {object}  utils.Response
// @Router       /api/geofences/{id} [delete]
func (c *geofenceController) Delete(ctx *gin.Context) {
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

// FindAllGeofences godoc
// @Summary      Listar geocercas
// @Description  Lista las geocercas activas (el usuario común ve solo las suyas); con include_inactive=true incluye las pausadas
// @Tags         geofences
// @Produce      json
// @Param        include_inactive  query  bool  false  "Incluir pausadas"
// @Success      200  {object}  utils.Response
// @Router       /api/geofences [get]
func (c *geofenceController) FindAll(ctx *gin.Context) {
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	includeInactive := strings.EqualFold(ctx.Query("include_inactive"), "true")
	res, err := c.service.FindAll(ctx.Request.Context(), includeInactive, who)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

// FindGeofenceByID godoc
// @Summary      Obtener una geocerca
// @Description  Devuelve la geocerca con sus puntos y su geometría GeoJSON
// @Tags         geofences
// @Produce      json
// @Param        id   path      string  true  "Geofence ID"
// @Success      200  {object}  utils.Response
// @Failure      404  {object}  utils.Response
// @Router       /api/geofences/{id} [get]
func (c *geofenceController) FindByID(ctx *gin.Context) {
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
