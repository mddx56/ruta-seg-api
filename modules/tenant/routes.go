package tenant

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	auth_service "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/tenant/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

// Provide registra el servicio de tenants. Va antes que cualquier ruta porque
// el middleware global de resolución de tenant depende de él.
func Provide(injector *do.Injector) service.TenantService {
	do.Provide(injector, service.NewTenantService)
	do.Provide(injector, controller.NewTenantController)
	return do.MustInvoke[service.TenantService](injector)
}

func RegisterRoutes(server *gin.Engine, injector *do.Injector) {
	tenantController := do.MustInvoke[controller.TenantController](injector)
	jwtService := do.MustInvokeNamed[auth_service.JWTService](injector, constants.JWTService)

	server.GET("/api/tenant/public", tenantController.GetPublic)

	tenantRoutes := server.Group("/api/tenants", middlewares.Authenticate(jwtService))
	{
		tenantRoutes.GET("", authz.Require(authz.Web(authz.WebTenantsView)), tenantController.List)
		tenantRoutes.POST("", authz.Require(authz.Web(authz.WebTenantsCreate)), tenantController.Create)
		tenantRoutes.PUT("/:id", authz.Require(authz.Web(authz.WebTenantsUpdate)), tenantController.Update)
		tenantRoutes.PATCH("/:id/status", authz.Require(authz.Web(authz.WebTenantsStatus)), tenantController.ChangeStatus)
	}
}
