package position

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/position/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/position/repository"
	positionService "github.com/Caknoooo/go-gin-clean-starter/modules/position/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
	"gorm.io/gorm"
)

func RegisterRoutes(server *gin.Engine, injector *do.Injector) {
	do.Provide(injector, func(i *do.Injector) (repository.PositionRepository, error) {
		db := do.MustInvokeNamed[*gorm.DB](i, constants.DB)
		redisService, _ := do.InvokeNamed[redisProvider.RedisService](i, "Redis")
		var cache redisProvider.DevicePositionCache
		if redisService != nil {
			cache = redisProvider.NewDevicePositionCache(redisService)
		}
		return repository.NewPositionRepository(db, cache), nil
	})

	do.Provide(injector, func(i *do.Injector) (positionService.PositionService, error) {
		repo := do.MustInvoke[repository.PositionRepository](i)
		return positionService.NewPositionService(repo), nil
	})

	do.Provide(injector, func(i *do.Injector) (positionService.DeviceOwnerResolver, error) {
		db := do.MustInvokeNamed[*gorm.DB](i, constants.DB)
		redisService, _ := do.InvokeNamed[redisProvider.RedisService](i, "Redis")
		var cache redisProvider.DeviceOwnerCache
		if redisService != nil {
			cache = redisProvider.NewDeviceOwnerCache(redisService)
		}
		return positionService.NewDeviceOwnerResolver(db, cache), nil
	})

	do.Provide(injector, func(i *do.Injector) (controller.PositionController, error) {
		svc := do.MustInvoke[positionService.PositionService](i)
		resolver := do.MustInvoke[positionService.DeviceOwnerResolver](i)
		return controller.NewPositionController(i, svc, resolver), nil
	})

	positionController := do.MustInvoke[controller.PositionController](injector)
	jwtService := do.MustInvokeNamed[service.JWTService](injector, constants.JWTService)

	routes := server.Group("/api/positions")
	{
		routes.GET("/history", middlewares.Authenticate(jwtService), positionController.GetDeviceHistory)
		routes.POST("", positionController.CreatePosition) // Sin autenticación

		routes.GET("/last", middlewares.Authenticate(jwtService), positionController.GetLastPosition)
		routes.GET("/latest", middlewares.Authenticate(jwtService), positionController.GetLastPositionsOfAllDevices)
		routes.GET("/device", middlewares.Authenticate(jwtService), positionController.GetPositionsByIMEI)
		routes.GET("/device-details", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebPositionsViewDetails)), positionController.GetPositionsWithVehicleInfoByIMEIAndDate)
		routes.GET("/coordinates", middlewares.Authenticate(jwtService), positionController.GetCoordinatesByIMEIAndDate)
		routes.GET("/route", middlewares.Authenticate(jwtService), positionController.GetDeviceRoute)
		routes.GET("/:id", middlewares.Authenticate(jwtService), positionController.GetPositionByID)
		// routes.DELETE("/:id", middlewares.Authenticate(jwtService), positionController.DeletePosition)
	}
}
