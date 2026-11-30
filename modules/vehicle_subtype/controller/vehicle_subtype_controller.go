package controller

import (
	"net/http"

	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_subtype/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_subtype/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
)

type VehicleSubtypeController interface {
	Create(ctx *gin.Context)
	FindAll(ctx *gin.Context)
	Update(ctx *gin.Context)
	ChangeStatus(ctx *gin.Context)
}

type vehicleSubtypeController struct {
	service service.VehicleSubtypeService
}

func NewVehicleSubtypeController(injector *do.Injector) (VehicleSubtypeController, error) {
	return &vehicleSubtypeController{service: do.MustInvoke[service.VehicleSubtypeService](injector)}, nil
}

func (c *vehicleSubtypeController) Create(ctx *gin.Context) {
	var req dto.VehicleSubtypeCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, utils.HumanizeBindingError(err), nil))
		return
	}
	res, err := c.service.Create(ctx.Request.Context(), req)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed(utils.GenericErrorMessage, utils.FriendlyError(err, nil), nil))
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess(dto.MESSAGE_CREATED, res))
}

func (c *vehicleSubtypeController) Update(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, dto.MESSAGE_FAILED_INVALID_ID, nil))
		return
	}
	var req dto.VehicleSubtypeUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, utils.HumanizeBindingError(err), nil))
		return
	}
	req.ID = id
	res, err := c.service.Update(ctx.Request.Context(), req)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed(utils.GenericErrorMessage, utils.FriendlyError(err, nil), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_UPDATED, res))
}

func (c *vehicleSubtypeController) ChangeStatus(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_INVALID_ID, dto.MESSAGE_FAILED_INVALID_ID, nil))
		return
	}
	if err := c.service.ChangeStatus(ctx.Request.Context(), id); err != nil {
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed(utils.GenericErrorMessage, utils.FriendlyError(err, nil), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_DELETED, nil))
}

// FindAll lista los subtipos activos; con ?vehicle_type_id= solo los de ese tipo.
func (c *vehicleSubtypeController) FindAll(ctx *gin.Context) {
	vehicleTypeID, err := utils.OptionalUUIDQuery(ctx, "vehicle_type_id")
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed(dto.MESSAGE_FAILED_BAD_REQUEST, err.Error(), nil))
		return
	}
	res, err := c.service.FindByVehicleType(ctx.Request.Context(), vehicleTypeID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed(utils.GenericErrorMessage, utils.FriendlyError(err, nil), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, res))
}
