package iam

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	authService "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

// RegisterRoutes expone la gestión de IAM, protegida por los permisos de la interfaz web.iam.* y web.platform.*.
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

	tenantAdmin := server.Group("/api/iam", middlewares.Authenticate(jwtService))
	{
		tenantAdmin.GET("/me", authz.MeHandler())

		tenantAdmin.GET("/roles", authz.Require(authz.Web(authz.WebRolesView)), iamController.ListRoles)
		tenantAdmin.POST("/roles", authz.Require(authz.Web(authz.WebRolesManage)), iamController.CreateRole)
		tenantAdmin.GET("/roles/:id", authz.Require(authz.Web(authz.WebRolesView)), iamController.GetRole)
		tenantAdmin.PUT("/roles/:id", authz.Require(authz.Web(authz.WebRolesManage)), iamController.UpdateRole)
		tenantAdmin.DELETE("/roles/:id", authz.Require(authz.Web(authz.WebRolesManage)), iamController.DeleteRole)
		tenantAdmin.POST("/roles/:id/copy", authz.Require(authz.Web(authz.WebRolesManage)), iamController.CopyRole)
		tenantAdmin.PUT("/roles/:id/default", authz.Require(authz.Web(authz.WebRolesManage)), iamController.SetDefaultRole)
		tenantAdmin.PUT("/roles/:id/permissions", authz.Require(authz.Web(authz.WebRolesManage)), iamController.ReplaceRolePermissions)
		tenantAdmin.POST("/roles/:id/permissions/preview", authz.Require(authz.Web(authz.WebRolesManage)), iamController.PreviewRolePermissions)
		tenantAdmin.GET("/roles/:id/users", authz.Require(authz.Web(authz.WebRolesView)), iamController.RoleUsers)

		tenantAdmin.GET("/templates", authz.Require(authz.Web(authz.WebRolesView)), iamController.ListTemplates)

		tenantAdmin.PUT("/users/:id/role", authz.Require(authz.Web(authz.WebUsersAssignRole)), iamController.ChangeUserRole)
		tenantAdmin.POST("/users/role/bulk", authz.Require(authz.Web(authz.WebUsersAssignRole)), iamController.ChangeUserRoleBulk)
		tenantAdmin.POST("/users/:id/role/preview", authz.Require(authz.Web(authz.WebUsersAssignRole)), iamController.PreviewUserRole)

		tenantAdmin.GET("/catalog", authz.Require(authz.Web(authz.WebRolesView)), iamController.Catalog)
		tenantAdmin.GET("/audit", authz.Require(authz.Web(authz.WebAuditView)), iamController.Audit)
		tenantAdmin.GET("/simulate", authz.Require(authz.Web(authz.WebSimulator)), iamController.Simulate)
	}

	platform := server.Group("/api/platform", middlewares.Authenticate(jwtService))
	{
		platform.GET("/templates", authz.Require(authz.Web(authz.WebTemplatesView)), iamController.ListTemplates)
		platform.POST("/templates", authz.Require(authz.Web(authz.WebTemplatesManage)), iamController.CreateTemplate)
		platform.GET("/templates/:id", authz.Require(authz.Web(authz.WebTemplatesView)), iamController.GetRole)
		platform.PUT("/templates/:id", authz.Require(authz.Web(authz.WebTemplatesManage)), iamController.UpdateRole)
		platform.DELETE("/templates/:id", authz.Require(authz.Web(authz.WebTemplatesManage)), iamController.DeleteRole)
		platform.PUT("/templates/:id/permissions", authz.Require(authz.Web(authz.WebTemplatesManage)), iamController.ReplaceRolePermissions)
		platform.POST("/templates/:id/permissions/preview", authz.Require(authz.Web(authz.WebTemplatesManage)), iamController.PreviewRolePermissions)

		platform.GET("/tenants/:id/access", authz.Require(authz.Web(authz.WebTenantsManageAccess)), iamController.GetTenantAccess)
		platform.PUT("/tenants/:id/access", authz.Require(authz.Web(authz.WebTenantsManageAccess)), iamController.UpdateTenantAccess)
		platform.POST("/tenants/:id/access/copy", authz.Require(authz.Web(authz.WebTenantsManageAccess)), iamController.CopyTenantAccess)

		platform.GET("/catalog", authz.Require(authz.Web(authz.WebCatalogView)), iamController.PlatformCatalog)
		platform.POST("/catalog/modules", authz.Require(authz.Web(authz.WebCatalogManage)), iamController.CreateCatalogModule)
		platform.POST("/catalog/interfaces", authz.Require(authz.Web(authz.WebCatalogManage)), iamController.CreateCatalogInterface)
		platform.POST("/catalog/interfaces/:code/actions", authz.Require(authz.Web(authz.WebCatalogManage)), iamController.AddCatalogAction)
		platform.DELETE("/catalog/interfaces/:code/actions/:action", authz.Require(authz.Web(authz.WebCatalogManage)), iamController.RemoveCatalogAction)
		platform.PUT("/catalog/modules/:code", authz.Require(authz.Web(authz.WebCatalogManage)), iamController.UpdateCatalogModule)
		platform.PUT("/catalog/interfaces/:code", authz.Require(authz.Web(authz.WebCatalogManage)), iamController.UpdateCatalogInterface)
		platform.PUT("/catalog/order", authz.Require(authz.Web(authz.WebCatalogManage)), iamController.ReorderCatalog)
		platform.POST("/catalog/sync", authz.Require(authz.Web(authz.WebCatalogManage)), iamController.SyncCatalog)

		platform.GET("/audit", authz.Require(authz.Web(authz.WebPlatformAuditView)), iamController.PlatformAudit)
	}
}
