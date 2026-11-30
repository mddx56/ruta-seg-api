package device_installation

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/repository"
	diService "github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

func RegisterRoutes(server *gin.Engine, injector *do.Injector) {
	do.Provide(injector, repository.NewDeviceInstallationRepository)
	do.Provide(injector, diService.NewDeviceInstallationService)
	do.Provide(injector, controller.NewDeviceInstallationController)

	diController := do.MustInvoke[controller.DeviceInstallationController](injector)
	jwtService := do.MustInvokeNamed[service.JWTService](injector, constants.JWTService)

	authenticated := middlewares.Authenticate(jwtService)
	staff := middlewares.AuthorizeInstallerOrAdmin(jwtService)

	routes := server.Group("/api/device-installations")
	{
		routes.POST("", authenticated, staff, diController.CreateInstallation)
		routes.POST("/quick", authenticated, staff, diController.QuickCreateInstallation)
		routes.GET("/mine", authenticated, diController.GetMyInstallations)
		routes.GET("", authenticated, staff, diController.GetAllInstallations)
		routes.GET("/history", authenticated, staff, diController.GetHistory)
		routes.GET("/device", authenticated, staff, diController.GetInstallationsByIMEI)
		routes.GET("/vehicle", authenticated, staff, diController.GetInstallationsByVehicleID)
		routes.PUT("/:id/uninstall", authenticated, staff, diController.UninstallInstallation)
	}
}
