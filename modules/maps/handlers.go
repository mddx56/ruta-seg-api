package maps

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Caknoooo/go-gin-clean-starter/modules/maps/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
)

type handlers struct {
	resolver       *service.LinkResolver
	geocoder       service.Geocoder
	resolveLimiter *service.RateLimiter
	geocodeLimiter *service.RateLimiter
}

type resolveLinkRequest struct {
	URL string `json:"url" binding:"required,max=2048"`
}

type resolveLinkResponse struct {
	URL string `json:"url"`
}

type reverseResponse struct {
	Place *service.Place `json:"place"`
}

func tooManyRequests(ctx *gin.Context) {
	ctx.JSON(http.StatusTooManyRequests, utils.BuildResponseFailed("Demasiadas solicitudes", "Espera un minuto antes de volver a intentar.", nil))
}

// ResolveMapsLink godoc
// @Summary      Resolver un enlace corto de Google Maps
// @Description  Sigue las redirecciones de un enlace corto (maps.app.goo.gl) y devuelve la dirección final, para leer sus coordenadas
// @Tags         maps
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body  resolveLinkRequest  true  "Enlace"
// @Success      200   {object}  utils.Response{data=resolveLinkResponse}
// @Failure      400   {object}  utils.Response
// @Failure      429   {object}  utils.Response
// @Failure      502   {object}  utils.Response
// @Router       /api/maps/resolve-link [post]
func (h *handlers) resolveLink(ctx *gin.Context) {
	var req resolveLinkRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("Solicitud Inválida", err.Error(), nil))
		return
	}
	if !h.resolveLimiter.Allow(ctx.GetString("user_id")) {
		tooManyRequests(ctx)
		return
	}

	finalURL, err := h.resolver.Resolve(ctx.Request.Context(), req.URL)
	switch {
	case err == nil:
		ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("Enlace resuelto", resolveLinkResponse{URL: finalURL}))
	case errors.Is(err, service.ErrLinkNotAllowed):
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("Enlace no permitido", err.Error(), nil))
	default:
		ctx.JSON(http.StatusBadGateway, utils.BuildResponseFailed("No se pudo abrir el enlace", err.Error(), nil))
	}
}

// parseCoordinate lee dos parámetros numéricos de la consulta; ok=false si faltan o no son números.
func parseCoordinate(ctx *gin.Context, latitudeKey, longitudeKey string) (service.Coordinate, bool) {
	latitude, latErr := strconv.ParseFloat(ctx.Query(latitudeKey), 64)
	longitude, lonErr := strconv.ParseFloat(ctx.Query(longitudeKey), 64)
	return service.Coordinate{Latitude: latitude, Longitude: longitude}, latErr == nil && lonErr == nil
}

func geocodeFailure(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrEmptyQuery), errors.Is(err, service.ErrInvalidLocation):
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("Solicitud Inválida", err.Error(), nil))
	default:
		ctx.JSON(http.StatusBadGateway, utils.BuildResponseFailed("No se pudo consultar las direcciones", err.Error(), nil))
	}
}

// Geocode godoc
// @Summary      Buscar una dirección o lugar
// @Description  Devuelve hasta 5 lugares que coinciden con el texto; con lat y lng se priorizan los cercanos
// @Tags         maps
// @Produce      json
// @Security     BearerAuth
// @Param        q    query  string  true   "Texto a buscar"
// @Param        lat  query  number  false  "Latitud de referencia"
// @Param        lng  query  number  false  "Longitud de referencia"
// @Success      200  {object}  utils.Response{data=[]service.Place}
// @Router       /api/maps/geocode [get]
func (h *handlers) geocode(ctx *gin.Context) {
	if !h.geocodeLimiter.Allow(ctx.GetString("user_id")) {
		tooManyRequests(ctx)
		return
	}
	var near *service.Coordinate
	if reference, ok := parseCoordinate(ctx, "lat", "lng"); ok {
		near = &reference
	}

	places, err := h.geocoder.Search(ctx.Request.Context(), ctx.Query("q"), near)
	if err != nil {
		geocodeFailure(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("Lugares encontrados", places))
}

// Reverse godoc
// @Summary      Dirección de unas coordenadas
// @Description  Devuelve la dirección más cercana al punto, o place nulo si no hay
// @Tags         maps
// @Produce      json
// @Security     BearerAuth
// @Param        lat  query  number  true  "Latitud"
// @Param        lng  query  number  true  "Longitud"
// @Success      200  {object}  utils.Response{data=reverseResponse}
// @Router       /api/maps/reverse [get]
func (h *handlers) reverse(ctx *gin.Context) {
	if !h.geocodeLimiter.Allow(ctx.GetString("user_id")) {
		tooManyRequests(ctx)
		return
	}
	coordinate, ok := parseCoordinate(ctx, "lat", "lng")
	if !ok {
		geocodeFailure(ctx, service.ErrInvalidLocation)
		return
	}

	place, err := h.geocoder.Reverse(ctx.Request.Context(), coordinate)
	if err != nil {
		geocodeFailure(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("Dirección", reverseResponse{Place: place}))
}
