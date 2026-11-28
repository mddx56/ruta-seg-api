package iam

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	authService "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

// RegisterRoutes expone solo la gestión de IAM. Todavía no aplica los permisos a las demás rutas:
// estas se protegen con los guards vigentes (admin del tenant y super_admin).
func RegisterRoutes(server *gin.Engine, injector *do.Injector) {
	do.Provide(injector, service.NewRoleService)
	do.Provide(injector, service.NewUserRoleService)
	do.Provide(injector, service.NewTenantAccessService)
	do.Provide(injector, service.NewCatalogService)
	do.Provide(injector, service.NewAuditService)
	do.Provide(injector, service.NewSimulatorService)
	do.Provide(injector, controller.NewIamController)

	iamController := do.MustInvoke[controller.IamController](injector)
	jwtService := do.MustInvokeNamed[authService.JWTService](injector, constants.JWTService)

	tenantAdmin := server.Group("/api/iam", middlewares.Authenticate(jwtService), middlewares.AuthorizeAdmin(jwtService))
	{
		tenantAdmin.GET("/roles", iamController.ListRoles)
		tenantAdmin.POST("/roles", iamController.CreateRole)
		tenantAdmin.GET("/roles/:id", iamController.GetRole)
		tenantAdmin.PUT("/roles/:id", iamController.UpdateRole)
		tenantAdmin.DELETE("/roles/:id", iamController.DeleteRole)
		tenantAdmin.POST("/roles/:id/copy", iamController.CopyRole)
		tenantAdmin.PUT("/roles/:id/default", iamController.SetDefaultRole)
		tenantAdmin.PUT("/roles/:id/permissions", iamController.ReplaceRolePermissions)
		tenantAdmin.POST("/roles/:id/permissions/preview", iamController.PreviewRolePermissions)
		tenantAdmin.GET("/roles/:id/users", iamController.RoleUsers)

		tenantAdmin.GET("/templates", iamController.ListTemplates)

		tenantAdmin.PUT("/users/:id/role", iamController.ChangeUserRole)
		tenantAdmin.POST("/users/role/bulk", iamController.ChangeUserRoleBulk)
		tenantAdmin.POST("/users/:id/role/preview", iamController.PreviewUserRole)

		tenantAdmin.GET("/catalog", iamController.Catalog)
		tenantAdmin.GET("/audit", iamController.Audit)
		tenantAdmin.GET("/simulate", iamController.Simulate)
	}

	platform := server.Group("/api/platform", middlewares.Authenticate(jwtService), middlewares.AuthorizeSuperAdmin(jwtService))
	{
		platform.GET("/templates", iamController.ListTemplates)
		platform.POST("/templates", iamController.CreateTemplate)
		platform.GET("/templates/:id", iamController.GetRole)
		platform.PUT("/templates/:id", iamController.UpdateRole)
		platform.DELETE("/templates/:id", iamController.DeleteRole)
		platform.PUT("/templates/:id/permissions", iamController.ReplaceRolePermissions)
		platform.POST("/templates/:id/permissions/preview", iamController.PreviewRolePermissions)

		platform.GET("/tenants/:id/access", iamController.GetTenantAccess)
		platform.PUT("/tenants/:id/access", iamController.UpdateTenantAccess)
		platform.POST("/tenants/:id/access/copy", iamController.CopyTenantAccess)

		platform.GET("/catalog", iamController.PlatformCatalog)
		platform.POST("/catalog/modules", iamController.CreateCatalogModule)
		platform.POST("/catalog/interfaces", iamController.CreateCatalogInterface)
		platform.POST("/catalog/interfaces/:code/actions", iamController.AddCatalogAction)
		platform.DELETE("/catalog/interfaces/:code/actions/:action", iamController.RemoveCatalogAction)
		platform.PUT("/catalog/modules/:code", iamController.UpdateCatalogModule)
		platform.PUT("/catalog/interfaces/:code", iamController.UpdateCatalogInterface)
		platform.PUT("/catalog/order", iamController.ReorderCatalog)
		platform.POST("/catalog/sync", iamController.SyncCatalog)

		platform.GET("/audit", iamController.PlatformAudit)
	}
}
