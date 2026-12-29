package controller

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/query"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/Caknoooo/go-pagination"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

type DeviceInstallationController interface {
	CreateInstallation(ctx *gin.Context)
	QuickCreateInstallation(ctx *gin.Context)
	GetMyInstallations(ctx *gin.Context)
	GetAllInstallations(ctx *gin.Context)
	GetInstallationsByIMEI(ctx *gin.Context)
	GetInstallationsByVehicleID(ctx *gin.Context)
	GetHistory(ctx *gin.Context)
	UninstallInstallation(ctx *gin.Context)
	GetActiveReport(ctx *gin.Context)
}

type deviceInstallationController struct {
	service service.DeviceInstallationService
	db      *gorm.DB
}

func NewDeviceInstallationController(injector *do.Injector) (DeviceInstallationController, error) {
	service := do.MustInvoke[service.DeviceInstallationService](injector)
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	return &deviceInstallationController{
		service: service,
		db:      db,
	}, nil
}


// respondFailure usa el status pedido solo para errores de negocio o de validación; cualquier otro es una falla del servidor.
func respondFailure(ctx *gin.Context, status int, message string, err error) {
	if !isClientError(err) {
		slog.ErrorContext(ctx.Request.Context(), message, "method", ctx.Request.Method, "route", ctx.FullPath(), "error", err.Error())
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed(message, utils.GenericErrorMessage, nil))
		return
	}
	ctx.JSON(status, utils.BuildResponseFailed(message, utils.FriendlyError(err, service.KnownErrors), nil))
}

func isClientError(err error) bool {
	for _, known := range service.KnownErrors {
		if errors.Is(err, known) {
			return true
		}
	}
	var validationErrors validator.ValidationErrors
	return errors.As(err, &validationErrors)
}

func respondBindingFailure(ctx *gin.Context, err error) {
	ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("Revisa los datos enviados", utils.HumanizeBindingError(err), nil))
}

func requireActor(ctx *gin.Context) (actor.Actor, bool) {
	who, ok := actor.FromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, utils.BuildResponseFailed("No autorizado", "Tu sesión no es válida. Vuelve a iniciar sesión.", nil))
	}
	return who, ok
}

// CreateInstallation godoc
// @Summary      Create a new device installation
// @Description  Create a new device-vehicle installation
// @Tags         device-installations
// @Accept       json
// @Produce      json
// @Param        installation  body      dto.DeviceInstallationCreateRequest  true  "Installation Request"
// @Success      201           {object}  utils.Response
// @Failure      400           {object}  utils.Response
// @Router       /api/device-installations [post]
func (c *deviceInstallationController) CreateInstallation(ctx *gin.Context) {
	var req dto.DeviceInstallationCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindingFailure(ctx, err)
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}

	result, err := c.service.Create(ctx.Request.Context(), who, req)
	if err != nil {
		respondFailure(ctx, http.StatusBadRequest, "No pudimos registrar la instalación", err)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess("Instalación registrada", result))
}

// QuickCreateInstallation godoc
// @Summary      Create a new device installation with IMEI and vehicle chassis
// @Description  Create a new device-vehicle installation using IMEI and vehicle chassis (for mobile quick registration)
// @Tags         device-installations
// @Accept       json
// @Produce      json
// @Param        installation  body      dto.DeviceInstallationQuickCreateRequest  true  "Quick Installation Request"
// @Success      201           {object}  utils.Response
// @Failure      400           {object}  utils.Response
// @Router       /api/device-installations/quick [post]
func (c *deviceInstallationController) QuickCreateInstallation(ctx *gin.Context) {
	var req dto.DeviceInstallationQuickCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindingFailure(ctx, err)
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}

	result, err := c.service.QuickCreate(ctx.Request.Context(), who, req)
	if err != nil {
		respondFailure(ctx, http.StatusBadRequest, "No pudimos registrar la instalación", err)
		return
	}
	ctx.JSON(http.StatusCreated, utils.BuildResponseSuccess("Instalación registrada", result))
}

// GetMyInstallations godoc
// @Summary      Get my device installations (mobile)
// @Description  Get active installations for vehicles owned by the authenticated user (mobile-friendly detail response)
// @Tags         device-installations
// @Accept       json
// @Produce      json
// @Success      200  {object}  utils.Response
// @Failure      401  {object}  utils.Response
// @Failure      500  {object}  utils.Response
// @Router       /api/device-installations/mine [get]
func (c *deviceInstallationController) GetMyInstallations(ctx *gin.Context) {
	userIDStr := ctx.MustGet("user_id").(string)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		res := utils.BuildResponseFailed("Invalid user ID in token", err.Error(), nil)
		ctx.JSON(http.StatusUnauthorized, res)
		return
	}

	result, err := c.service.GetMine(ctx.Request.Context(), userID)
	if err != nil {
		respondFailure(ctx, http.StatusInternalServerError, "No pudimos obtener tus instalaciones", err)
		return
	}

	res := utils.BuildResponseSuccess("Mis instalaciones obtenidas exitosamente", result)
	ctx.JSON(http.StatusOK, res)
}

// GetAllInstallations godoc
// @Summary      Get all device installations
// @Description  Get a paginated list of all device-vehicle installations
// @Tags         device-installations
// @Accept       json
// @Produce      json
// @Param        page      query     int     false  "Page number"
// @Param        limit     query     int     false  "Items per page"
// @Param        sort      query     string  false  "Sort field"
// @Param        order     query     string  false  "Sort order (asc, desc)"
// @Param        search    query     string  false  "Search term"
// @Param        includes  query     string  false  "Relations to include (comma separated)"
// @Success      200  {object}  utils.Response
// @Failure      400  {object}  utils.Response
// @Router       /api/device-installations [get]
func (c *deviceInstallationController) GetAllInstallations(ctx *gin.Context) {
	filter := &query.DeviceInstallationFilter{}
	filter.BindPagination(ctx)

	if err := ctx.ShouldBindQuery(filter); err != nil {
		respondBindingFailure(ctx, err)
		return
	}
	filter.Includes = append(filter.Includes, query.RequiredIncludes...)

	installations, total, err := pagination.PaginatedQueryWithIncludable[query.DeviceInstallation](c.db.WithContext(ctx.Request.Context()), filter)
	if err != nil {
		respondFailure(ctx, http.StatusBadRequest, "No pudimos obtener las instalaciones", err)
		return
	}
	query.Enrich(installations)

	paginationResponse := pagination.CalculatePagination(filter.Pagination, total)
	ctx.JSON(http.StatusOK, pagination.NewPaginatedResponse(http.StatusOK, "Instalaciones obtenidas", utils.NonNil(installations), paginationResponse))
}

// GetInstallationsByIMEI godoc
// @Summary      Get installations by IMEI
// @Description  Get all vehicle installations for a specific device (IMEI)
// @Tags         device-installations
// @Accept       json
// @Produce      json
// @Param        imei  query     string  true  "IMEI"
// @Success      200        {object}  utils.Response
// @Failure      400        {object}  utils.Response
// @Router       /api/device-installations/device [get]
func (c *deviceInstallationController) GetInstallationsByIMEI(ctx *gin.Context) {
	imei := ctx.Query("imei")
	if imei == "" {
		respondFailure(ctx, http.StatusBadRequest, "Falta el dispositivo", service.ErrHistoryFilterRequired)
		return
	}

	result, err := c.service.GetByIMEI(ctx.Request.Context(), imei)
	if err != nil {
		respondFailure(ctx, http.StatusBadRequest, "No pudimos obtener las instalaciones", err)
		return
	}

	res := utils.BuildResponseSuccess("Instalaciones obtenidas exitosamente", result)
	ctx.JSON(http.StatusOK, res)
}

// GetInstallationsByVehicleID godoc
// @Summary      Get installations by vehicle ID
// @Description  Get all device installations for a specific vehicle
// @Tags         device-installations
// @Accept       json
// @Produce      json
// @Param        vehicle_id  query     string  true  "Vehicle ID"
// @Success      200         {object}  utils.Response
// @Failure      400         {object}  utils.Response
// @Router       /api/device-installations/vehicle [get]
func (c *deviceInstallationController) GetInstallationsByVehicleID(ctx *gin.Context) {
	vehicleID, err := uuid.Parse(ctx.Query("vehicle_id"))
	if err != nil {
		respondFailure(ctx, http.StatusBadRequest, "Vehículo inválido", service.ErrVehicleNotFound)
		return
	}

	result, err := c.service.GetByVehicleID(ctx.Request.Context(), vehicleID)
	if err != nil {
		respondFailure(ctx, http.StatusBadRequest, "No pudimos obtener las instalaciones", err)
		return
	}

	res := utils.BuildResponseSuccess("Instalaciones obtenidas exitosamente", result)
	ctx.JSON(http.StatusOK, res)
}

// GetHistory godoc
// @Summary      Historial de instalaciones
// @Description  Instalaciones de un dispositivo (imei) o de un vehículo (vehicle_id), con quién instaló y quién retiró
// @Tags         device-installations
// @Produce      json
// @Param        imei        query  string  false  "IMEI"
// @Param        vehicle_id  query  string  false  "ID del vehículo"
// @Success      200  {object}  utils.Response
// @Router       /api/device-installations/history [get]
func (c *deviceInstallationController) GetHistory(ctx *gin.Context) {
	var vehicleID *uuid.UUID
	if raw := ctx.Query("vehicle_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			respondFailure(ctx, http.StatusBadRequest, "Vehículo inválido", service.ErrVehicleNotFound)
			return
		}
		vehicleID = &parsed
	}

	result, err := c.service.History(ctx.Request.Context(), ctx.Query("imei"), vehicleID)
	if err != nil {
		respondFailure(ctx, http.StatusBadRequest, "No pudimos obtener el historial", err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("Historial obtenido", result))
}

// UninstallInstallation godoc
// @Summary      Uninstall a device
// @Description  End a device installation by setting the removed_at timestamp
// @Tags         device-installations
// @Accept       json
// @Produce      json
// @Param        id            path      string                                   true  "Installation ID"
// @Param        uninstallation body     dto.DeviceInstallationUninstallRequest  true  "Uninstall Request"
// @Success      200           {object}  utils.Response
// @Failure      400           {object}  utils.Response
// @Router       /api/device-installations/{id}/uninstall [put]
func (c *deviceInstallationController) UninstallInstallation(ctx *gin.Context) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		respondFailure(ctx, http.StatusBadRequest, "Instalación inválida", service.ErrInstallationNotFound)
		return
	}

	var req dto.DeviceInstallationUninstallRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindingFailure(ctx, err)
		return
	}
	who, ok := requireActor(ctx)
	if !ok {
		return
	}

	result, err := c.service.Uninstall(ctx.Request.Context(), who, id, req)
	if err != nil {
		respondFailure(ctx, http.StatusBadRequest, "No pudimos desinstalar el dispositivo", err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("Dispositivo desinstalado", result))
}

// GetActiveReport godoc
// @Summary      Reporte de instalaciones activas
// @Description  Todas las instalaciones vigentes, sin paginar
// @Tags         device-installations
// @Produce      json
// @Success      200  {object}  utils.Response
// @Router       /api/device-installations/report [get]
func (c *deviceInstallationController) GetActiveReport(ctx *gin.Context) {
	result, err := c.service.ActiveReport(ctx.Request.Context())
	if err != nil {
		respondFailure(ctx, http.StatusInternalServerError, "No pudimos generar el reporte", err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("Reporte generado", result))
}
