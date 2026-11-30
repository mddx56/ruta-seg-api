package notificationevent

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	authservice "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_event/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_event/repository"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

func RegisterRoutes(server *gin.Engine, injector *do.Injector) {
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	repo := repository.NewEventRepository(db)
	jwtService := do.MustInvokeNamed[authservice.JWTService](injector, constants.JWTService)

	group := server.Group("/api/notification-events", middlewares.Authenticate(jwtService), middlewares.AuthorizeAdminOrUser(jwtService))
	{
		group.GET("", func(ctx *gin.Context) { list(ctx, repo) })
		group.PATCH("/:id/resolve", func(ctx *gin.Context) { resolve(ctx, repo) })
	}
}

func parseFilter(ctx *gin.Context) dto.EventFilter {
	filter := dto.EventFilter{
		Page:     positiveInt(ctx.Query("page"), 1),
		PerPage:  positiveInt(ctx.Query("per_page"), dto.DefaultPerPage),
		IMEI:     strings.TrimSpace(ctx.Query("imei")),
		TypeCode: strings.TrimSpace(ctx.Query("type_code")),
	}
	if filter.PerPage > dto.MaxPerPage {
		filter.PerPage = dto.MaxPerPage
	}
	if raw := ctx.Query("resolved"); raw != "" {
		if resolved, err := strconv.ParseBool(raw); err == nil {
			filter.Resolved = &resolved
		}
	}
	filter.From = parseTime(ctx.Query("from"), false)
	filter.To = parseTime(ctx.Query("to"), true)
	return filter
}

func positiveInt(raw string, fallback int) int {
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return fallback
	}
	return value
}

// parseTime acepta RFC3339 o una fecha (YYYY-MM-DD); una fecha de fin incluye el día completo.
func parseTime(raw string, endOfDay bool) *time.Time {
	if raw == "" {
		return nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed
	}
	if parsed, err := time.Parse("2006-01-02", raw); err == nil {
		if endOfDay {
			parsed = parsed.Add(24*time.Hour - time.Second)
		}
		return &parsed
	}
	return nil
}

// ListNotificationEvents godoc
// @Summary      Historial de eventos
// @Description  Eventos detectados (el usuario común ve solo los de sus vehículos), con filtros y paginación
// @Tags         notification-events
// @Produce      json
// @Security     BearerAuth
// @Param        page      query  int     false  "Página"
// @Param        per_page  query  int     false  "Por página (máx. 100)"
// @Param        imei      query  string  false  "IMEI"
// @Param        type_code query  string  false  "Código del tipo"
// @Param        resolved  query  bool    false  "Resueltos o pendientes"
// @Param        from      query  string   false  "Desde (RFC3339 o YYYY-MM-DD)"
// @Param        to        query  string   false  "Hasta (RFC3339 o YYYY-MM-DD)"
// @Success      200  {object}  utils.Response{data=dto.EventPage}
// @Router       /api/notification-events [get]
func list(ctx *gin.Context, repo repository.EventRepository) {
	who, ok := actor.FromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, utils.BuildResponseFailed("No autorizado", "Tu sesión no es válida.", nil))
		return
	}
	page, err := repo.Find(ctx.Request.Context(), parseFilter(ctx), who.OwnerScope())
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed("Error Interno", err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS, page))
}

// ResolveNotificationEvent godoc
// @Summary      Marcar un evento como resuelto
// @Tags         notification-events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path  string                true  "Event ID"
// @Param        body  body  dto.ResolveRequest    false "Notas"
// @Success      200  {object}  utils.Response
// @Failure      404  {object}  utils.Response
// @Router       /api/notification-events/{id}/resolve [patch]
func resolve(ctx *gin.Context, repo repository.EventRepository) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("ID inválido", err.Error(), nil))
		return
	}
	var req dto.ResolveRequest
	if err := ctx.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("Petición incorrecta", err.Error(), nil))
		return
	}
	who, ok := actor.FromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, utils.BuildResponseFailed("No autorizado", "Tu sesión no es válida.", nil))
		return
	}

	if err := repo.Resolve(ctx.Request.Context(), id, who.UserID, strings.TrimSpace(req.Notes), who.OwnerScope()); err != nil {
		if errors.Is(err, dto.ErrEventNotFound) {
			ctx.JSON(http.StatusNotFound, utils.BuildResponseFailed("No encontrado", err.Error(), nil))
			return
		}
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed("Error Interno", err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess(dto.MESSAGE_RESOLVED, nil))
}
