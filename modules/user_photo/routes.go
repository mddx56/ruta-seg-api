package user_photo

import (
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	auth_service "github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/user_photo/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/user_photo/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/gin-gonic/gin"
	"github.com/samber/do"
)

func RegisterRoutes(router *gin.Engine, injector *do.Injector) {
	jwtService := do.MustInvokeNamed[auth_service.JWTService](injector, constants.JWTService)

	do.Provide(injector, service.NewUserPhotoService)
	do.Provide(injector, controller.NewUserPhotoController)

	photoController := do.MustInvoke[controller.UserPhotoController](injector)

	group := router.Group("/api/user/me/photo", middlewares.Authenticate(jwtService))
	{
		group.POST("/upload-url", photoController.UploadURL)
		group.PUT("", photoController.Save)
		group.DELETE("", photoController.Remove)
	}
}
