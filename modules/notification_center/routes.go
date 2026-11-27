package notification_center

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	auth_service "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/repository"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

// /api/notifications es de micros (en pausa); este módulo usa su propia ruta.
func RegisterRoutes(router *gin.Engine, injector *do.Injector) {
	do.Provide(injector, repository.NewUserNotificationRepository)
	do.Provide(injector, repository.NewNotificationTypeRepository)
	do.Provide(injector, repository.NewPreferenceRepository)
	do.Provide(injector, service.NewNotificationCenterService)
	do.Provide(injector, service.NewNotificationTypeService)
	do.Provide(injector, controller.NewNotificationCenterController)
	do.Provide(injector, controller.NewNotificationTypeController)

	notificationController := do.MustInvoke[controller.NotificationCenterController](injector)
	typeController := do.MustInvoke[controller.NotificationTypeController](injector)
	jwtService := do.MustInvokeNamed[auth_service.JWTService](injector, constants.JWTService)

	centerGroup := router.Group("/api/notification-center", middlewares.Authenticate(jwtService))
	{
		centerGroup.GET("", notificationController.FindAllMine)
		centerGroup.GET("/unread-count", notificationController.CountUnread)
		centerGroup.PATCH("/read-all", notificationController.MarkAllRead)
		centerGroup.PATCH("/:id/read", notificationController.MarkRead)
		centerGroup.GET("/preferences", notificationController.FindMyPreferences)
		centerGroup.PUT("/preferences", notificationController.UpdateMyPreferences)
	}

	typeGroup := router.Group("/api/notification-types", middlewares.Authenticate(jwtService))
	{
		typeGroup.GET("", typeController.FindAll)
		typeGroup.POST("", middlewares.AuthorizeSuperAdmin(jwtService), typeController.Create)
		typeGroup.PUT("/:id", middlewares.AuthorizeSuperAdmin(jwtService), typeController.Update)
		typeGroup.PATCH("/:id/status", middlewares.AuthorizeSuperAdmin(jwtService), typeController.ChangeStatus)
	}
}
