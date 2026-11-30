package maps

import (
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	authservice "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/maps/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

const (
	resolveLimit  = 20
	geocodeLimit  = 120
	limitInterval = time.Minute
)

func RegisterRoutes(server *gin.Engine, injector *do.Injector) {
	endpoints := &handlers{
		resolver:       service.NewGoogleLinkResolver(),
		geocoder:       service.NewDefaultGeocoder(redisCache(injector)),
		resolveLimiter: service.NewRateLimiter(resolveLimit, limitInterval),
		geocodeLimiter: service.NewRateLimiter(geocodeLimit, limitInterval),
	}
	jwtService := do.MustInvokeNamed[authservice.JWTService](injector, constants.JWTService)

	group := server.Group("/api/maps", middlewares.Authenticate(jwtService))
	{
		group.POST("/resolve-link", endpoints.resolveLink)
		group.GET("/geocode", endpoints.geocode)
		group.GET("/reverse", endpoints.reverse)
	}
}

// redisCache devuelve la caché de direcciones, o nil (sin caché) si Redis no está disponible.
func redisCache(injector *do.Injector) service.Cache {
	redis, err := do.InvokeNamed[redisProvider.RedisService](injector, "Redis")
	if err != nil || redis == nil {
		return nil
	}
	return service.NewRedisCache(redis)
}
