package device_installation

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/repository"
	diService "github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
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

	routes := server.Group("/api/device-installations")
	{
		routes.POST("", authenticated, authz.Require(authz.Web(authz.WebInstallationsCreate)), diController.CreateInstallation)
		routes.POST("/quick", authenticated, authz.Require(authz.Web(authz.WebInstallationsQuickCreate)), diController.QuickCreateInstallation)
		routes.GET("/mine", authenticated, diController.GetMyInstallations)
		routes.GET("", authenticated, authz.Require(authz.Web(authz.WebInstallationsView)), diController.GetAllInstallations)
		routes.GET("/report", authenticated, authz.Require(authz.Web(authz.WebInstallationsView)), diController.GetActiveReport)
		routes.GET("/history", authenticated, authz.Require(authz.Web(authz.WebInstallationsView)), diController.GetHistory)
		routes.GET("/device", authenticated, authz.Require(authz.Web(authz.WebInstallationsView)), diController.GetInstallationsByIMEI)
		routes.GET("/vehicle", authenticated, authz.Require(authz.Web(authz.WebInstallationsView)), diController.GetInstallationsByVehicleID)
		routes.PUT("/:id/uninstall", authenticated, authz.Require(authz.Web(authz.WebInstallationsUninstall)), diController.UninstallInstallation)
	}
}
