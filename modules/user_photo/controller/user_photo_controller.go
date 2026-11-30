package controller

import (
	"errors"
	"net/http"

	"github.com/Caknoooo/go-gin-clean-starter/modules/user_photo/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/user_photo/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

type UserPhotoController interface {
	UploadURL(ctx *gin.Context)
	Save(ctx *gin.Context)
	Remove(ctx *gin.Context)
}

type userPhotoController struct {
	service service.UserPhotoService
}

func NewUserPhotoController(injector *do.Injector) (UserPhotoController, error) {
	return &userPhotoController{service: do.MustInvoke[service.UserPhotoService](injector)}, nil
}

var badRequestErrors = []error{service.ErrInvalidContentType, service.ErrPhotoTooBig, service.ErrInvalidKey}

func respondError(ctx *gin.Context, err error) {
	if errors.Is(err, service.ErrStorageNotConfigured) {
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

func requireActor(ctx *gin.Context) (actor.Actor, bool) {
	who, ok := actor.FromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, utils.BuildResponseFailed("No autorizado", "Tu sesión no es válida. Vuelve a iniciar sesión.", nil))
	}
	return who, ok
}

func (c *userPhotoController) UploadURL(ctx *gin.Context) {
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	var req dto.UploadURLRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, utils.HumanizeBindingError(err), nil))
		return
	}
	res, err := c.service.UploadURL(ctx.Request.Context(), who, req)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

func (c *userPhotoController) Save(ctx *gin.Context) {
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	var req dto.SavePhotoRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, utils.HumanizeBindingError(err), nil))
		return
	}
	res, err := c.service.Save(ctx.Request.Context(), who, req)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, res))
}

func (c *userPhotoController) Remove(ctx *gin.Context) {
	who, ok := requireActor(ctx)
	if !ok {
		return
	}
	if err := c.service.Remove(ctx.Request.Context(), who); err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_DELETED, nil))
}
