package audit

import (
	"github.com/Caknoooo/go-gin-clean-starter/modules/audit/service"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

// RegisterRoutes solo registra el servicio de auditoría; el historial se expone desde cada módulo.
func RegisterRoutes(_ *gin.Engine, injector *do.Injector) {
	do.Provide(injector, service.NewChangeLogService)
}
