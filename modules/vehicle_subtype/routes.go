package vehicle_subtype

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	auth_service "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_subtype/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_subtype/repository"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_subtype/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

func RegisterRoutes(router *gin.Engine, injector *do.Injector) {
	jwtService := do.MustInvokeNamed[auth_service.JWTService](injector, constants.JWTService)

	do.Provide(injector, repository.NewVehicleSubtypeRepository)
	do.Provide(injector, service.NewVehicleSubtypeService)
	do.Provide(injector, controller.NewVehicleSubtypeController)

	subtypeController := do.MustInvoke[controller.VehicleSubtypeController](injector)

	group := router.Group("/api/vehicle-subtypes")
	{
		group.POST("", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebVehicleTypesCreate)), subtypeController.Create)
		group.GET("", subtypeController.FindAll)
		// Catálogo global: editarlo afecta a todos los tenants.
		group.PUT("/:id", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebVehicleTypesUpdate)), subtypeController.Update)
		group.PATCH("/:id/status", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebVehicleTypesStatus)), subtypeController.ChangeStatus)
	}
}
