package model

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	auth_service "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/modules/model/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/model/repository"
	"github.com/Caknoooo/go-gin-clean-starter/modules/model/service"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

func RegisterRoutes(router *gin.Engine, injector *do.Injector) {
	jwtService := do.MustInvokeNamed[auth_service.JWTService](injector, constants.JWTService)

	// Register dependencies
	do.Provide(injector, repository.NewModelRepository)
	do.Provide(injector, service.NewModelService)
	do.Provide(injector, controller.NewModelController)

	// Invoke controller
	modelController := do.MustInvoke[controller.ModelController](injector)

	// Define routes
	modelGroup := router.Group("/api/models")
	{
		modelGroup.POST("", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebModelsCreate)), modelController.Create)
		modelGroup.GET("", modelController.FindAll)
		modelGroup.GET("/:id", modelController.FindByID)
		// Catálogo global: editarlo afecta a todos los tenants.
		modelGroup.PUT("/:id", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebModelsUpdate)), modelController.Update)
		modelGroup.PATCH("/:id/status", middlewares.Authenticate(jwtService), authz.Require(authz.Web(authz.WebModelsStatus)), modelController.ChangeStatus)
	}
}
