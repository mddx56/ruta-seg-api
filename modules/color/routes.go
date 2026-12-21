package color

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	auth_service "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/color/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/color/repository"
	"github.com/Caknoooo/go-gin-clean-starter/modules/color/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

func RegisterRoutes(router *gin.Engine, injector *do.Injector) {
	jwtService := do.MustInvokeNamed[auth_service.JWTService](injector, constants.JWTService)

	do.Provide(injector, repository.NewColorRepository)
	do.Provide(injector, service.NewColorService)
	do.Provide(injector, controller.NewColorController)

	colorController := do.MustInvoke[controller.ColorController](injector)

	colors := router.Group("/api/colors")
	{
		colors.GET("", colorController.FindAll)
		colors.POST("", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebModelsCreate)), colorController.Create)
		colors.PUT("/:id", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebModelsUpdate)), colorController.Update)
		colors.PATCH("/:id/status", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebModelsStatus)), colorController.ChangeStatus)
	}

	// Catálogo global: asignar colores a un modelo afecta a todos los tenants.
	modelColors := router.Group("/api/models/:id/colors")
	{
		modelColors.GET("", colorController.FindByModel)
		modelColors.PUT("", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebModelsUpdate)), colorController.SetModelColors)
	}
}
