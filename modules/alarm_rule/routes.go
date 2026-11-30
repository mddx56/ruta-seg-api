package alarm_rule

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/repository"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/service"
	auth_service "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
	"gorm.io/gorm"
)

func RegisterRoutes(server *gin.Engine, injector *do.Injector) {
	do.Provide(injector, func(i *do.Injector) (repository.AlarmRuleRepository, error) {
		db := do.MustInvokeNamed[*gorm.DB](i, constants.DB)
		return repository.NewAlarmRuleRepository(db), nil
	})

	do.Provide(injector, func(i *do.Injector) (service.AlarmRuleService, error) {
		repo := do.MustInvoke[repository.AlarmRuleRepository](i)
		return service.NewAlarmRuleService(repo, i), nil
	})

	do.Provide(injector, func(i *do.Injector) (controller.AlarmRuleController, error) {
		return controller.NewAlarmRuleController(do.MustInvoke[service.AlarmRuleService](i)), nil
	})

	alarmRuleController := do.MustInvoke[controller.AlarmRuleController](injector)
	jwtService := do.MustInvokeNamed[auth_service.JWTService](injector, constants.JWTService)

	alarmRuleRoutes := server.Group("/api/alarm_rules", middlewares.Authenticate(jwtService), middlewares.AuthorizeAdminOrUser(jwtService))
	{
		alarmRuleRoutes.GET("", alarmRuleController.FindAll)
		alarmRuleRoutes.GET("/types", alarmRuleController.ListRuleTypes)
		alarmRuleRoutes.GET("/:id", alarmRuleController.FindByID)
		alarmRuleRoutes.POST("", alarmRuleController.Create)
		alarmRuleRoutes.PUT("/:id", alarmRuleController.Update)
		alarmRuleRoutes.PATCH("/:id/status", alarmRuleController.ToggleActive)
		alarmRuleRoutes.DELETE("/:id", alarmRuleController.Delete)
	}
}
