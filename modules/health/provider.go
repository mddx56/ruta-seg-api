package health

import (
	"github.com/Caknoooo/go-gin-clean-starter/modules/health/controller"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/samber/do"
	"gorm.io/gorm"
)

func ProvideHealthController(i *do.Injector) (controller.HealthController, error) {
	db := do.MustInvokeNamed[*gorm.DB](i, constants.DB)
	redisService, _ := do.InvokeNamed[redisProvider.RedisService](i, "Redis")
	return controller.NewHealthController(db, redisService), nil
}
