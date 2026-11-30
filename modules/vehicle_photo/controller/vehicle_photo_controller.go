package controller

import (
	"errors"
	"net/http"

	vehicleService "github.com/Caknoooo/go-gin-clean-starter/modules/vehicle/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_photo/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_photo/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
)

type VehiclePhotoController interface {
	UploadURLs(ctx *gin.Context)
	Register(ctx *gin.Context)
	List(ctx *gin.Context)
	SetPrimary(ctx *gin.Context)
	Delete(ctx *gin.Context)
}

type vehiclePhotoController struct {
	service service.VehiclePhotoService
}

func NewVehiclePhotoController(injector *do.Injector) (VehiclePhotoController, error) {
	return &vehiclePhotoController{service: do.MustInvoke[service.VehiclePhotoService](injector)}, nil
}

var badRequestErrors = []error{
	service.ErrInvalidContentType,
	service.ErrPhotoTooBig,
	service.ErrThumbTooBig,
	service.ErrTooManyPhotos,
	service.ErrInvalidKey,
}

func respondError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, vehicleService.ErrVehicleNotFound):
		ctx.JSON(http.StatusNotFound, utils.BuildResponseFailed(err.Error(), err.Error(), nil))
		return
	case errors.Is(err, service.ErrPhotoNotFound):
		ctx.JSON(http.StatusNotFound, utils.BuildResponseFailed(err.Error(), err.Error(), nil))
		return
	case errors.Is(err, service.ErrStorageNotConfigured):
		ctx.JSON(http.StatusServiceUnavailable, utils.BuildResponseFailed(err.Error(), err.Error(), nil))
		return
	}
	for _, known := range badRequestErrors {
		if errors.Is(err, known) {
			ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, known.Error(), nil))
			return
		}
	}
	ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed(utils.GenericErrorMessage, utils.FriendlyError(err, nil), nil))
}

func parseIDs(ctx *gin.Context, withPhoto bool) (actor.Actor, uuid.UUID, uuid.UUID, bool) {
	who, ok := actor.FromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, utils.BuildResponseFailed("No autorizado", "Tu sesión no es válida. Vuelve a iniciar sesión.", nil))
		return who, uuid.Nil, uuid.Nil, false
	}
	vehicleID, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		respondError(ctx, vehicleService.ErrVehicleNotFound)
		return who, uuid.Nil, uuid.Nil, false
	}
	var photoID uuid.UUID
	if withPhoto {
		if photoID, err = uuid.Parse(ctx.Param("photoId")); err != nil {
			respondError(ctx, service.ErrPhotoNotFound)
			return who, uuid.Nil, uuid.Nil, false
		}
	}
	return who, vehicleID, photoID, true
}

func (c *vehiclePhotoController) UploadURLs(ctx *gin.Context) {
	who, vehicleID, _, ok := parseIDs(ctx, false)
	if !ok {
		return
	}
	var req dto.UploadURLRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, utils.HumanizeBindingError(err), nil))
		return
	}
	res, err := c.service.UploadURLs(ctx.Request.Context(), who, vehicleID, req)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

func (c *vehiclePhotoController) Register(ctx *gin.Context) {
	who, vehicleID, _, ok := parseIDs(ctx, false)
	if !ok {
		return
	}
	var req dto.RegisterPhotoRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, utils.HumanizeBindingError(err), nil))
		return
	}
	res, err := c.service.Register(ctx.Request.Context(), who, vehicleID, req)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MESSAGE_CREATED, res))
}

func (c *vehiclePhotoController) List(ctx *gin.Context) {
	who, vehicleID, _, ok := parseIDs(ctx, false)
	if !ok {
		return
	}
	res, err := c.service.List(ctx.Request.Context(), who, vehicleID)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

func (c *vehiclePhotoController) SetPrimary(ctx *gin.Context) {
	who, vehicleID, photoID, ok := parseIDs(ctx, true)
	if !ok {
		return
	}
	if err := c.service.SetPrimary(ctx.Request.Context(), who, vehicleID, photoID); err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, nil))
}

func (c *vehiclePhotoController) Delete(ctx *gin.Context) {
	who, vehicleID, photoID, ok := parseIDs(ctx, true)
	if !ok {
		return
	}
	if err := c.service.Delete(ctx.Request.Context(), who, vehicleID, photoID); err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_DELETED, nil))
}
