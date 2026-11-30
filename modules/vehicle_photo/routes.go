package vehicle_photo

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	auth_service "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_photo/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_photo/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

func RegisterRoutes(router *gin.Engine, injector *do.Injector) {
	jwtService := do.MustInvokeNamed[auth_service.JWTService](injector, constants.JWTService)

	do.Provide(injector, service.NewVehiclePhotoService)
	do.Provide(injector, controller.NewVehiclePhotoController)

	photoController := do.MustInvoke[controller.VehiclePhotoController](injector)

	group := router.Group("/api/vehicles/:id/photos", middlewares.Authenticate(jwtService))
	{
		group.GET("", photoController.List)
		group.POST("", photoController.Register)
		group.POST("/upload-url", photoController.UploadURLs)
		group.PATCH("/:photoId/primary", photoController.SetPrimary)
		group.DELETE("/:photoId", photoController.Delete)
	}
}
