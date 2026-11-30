package controller

import (
	"net/http"

	"github.com/Caknoooo/go-gin-clean-starter/modules/color/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/color/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
)

type ColorController interface {
	Create(ctx *gin.Context)
	FindAll(ctx *gin.Context)
	Update(ctx *gin.Context)
	ChangeStatus(ctx *gin.Context)
	FindByModel(ctx *gin.Context)
	SetModelColors(ctx *gin.Context)
}

type colorController struct {
	service service.ColorService
}

func NewColorController(injector *do.Injector) (ColorController, error) {
	return &colorController{service: do.MustInvoke[service.ColorService](injector)}, nil
}

func (c *colorController) fail(ctx *gin.Context, status int, message string, err error) {
	ctx.JSON(status, utils.BuildResponseFailed(message, utils.FriendlyError(err, nil), nil))
}

func (c *colorController) Create(ctx *gin.Context) {
	var req dto.ColorCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, utils.HumanizeBindingError(err), nil))
		return
	}
	res, err := c.service.Create(ctx.Request.Context(), req)
	if err != nil {
		c.fail(ctx, http.StatusInternalServerError, utils.GenericErrorMessage, err)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MESSAGE_CREATED, res))
}

func (c *colorController) Update(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, dto.MESSAGE_FAILED_INVALID_ID, nil))
		return
	}
	var req dto.ColorUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, utils.HumanizeBindingError(err), nil))
		return
	}
	req.ID = id
	res, err := c.service.Update(ctx.Request.Context(), req)
	if err != nil {
		c.fail(ctx, http.StatusInternalServerError, utils.GenericErrorMessage, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, res))
}

func (c *colorController) ChangeStatus(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, dto.MESSAGE_FAILED_INVALID_ID, nil))
		return
	}
	if err := c.service.ChangeStatus(ctx.Request.Context(), id); err != nil {
		c.fail(ctx, http.StatusInternalServerError, utils.GenericErrorMessage, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_DELETED, nil))
}

func (c *colorController) FindAll(ctx *gin.Context) {
	res, err := c.service.FindAll(ctx.Request.Context())
	if err != nil {
		c.fail(ctx, http.StatusInternalServerError, utils.GenericErrorMessage, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

func (c *colorController) FindByModel(ctx *gin.Context) {
	modelID, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, dto.MESSAGE_FAILED_INVALID_ID, nil))
		return
	}
	res, err := c.service.FindByModel(ctx.Request.Context(), modelID)
	if err != nil {
		c.fail(ctx, http.StatusInternalServerError, utils.GenericErrorMessage, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}

func (c *colorController) SetModelColors(ctx *gin.Context) {
	modelID, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, dto.MESSAGE_FAILED_INVALID_ID, nil))
		return
	}
	var req dto.ModelColorsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, utils.HumanizeBindingError(err), nil))
		return
	}
	if err := c.service.SetModelColors(ctx.Request.Context(), modelID, req.ColorIDs); err != nil {
		c.fail(ctx, http.StatusInternalServerError, utils.GenericErrorMessage, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, nil))
}
