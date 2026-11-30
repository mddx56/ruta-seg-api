package middlewares

import (
	"net/http"

	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/user/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
)

// AuthorizeAdmin middleware verifies that the authenticated user has admin role
func AuthorizeAdmin(jwtService service.JWTService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token, exists := ctx.Get("token")
		if !exists {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Token no encontrado en el contexto", nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		tokenStr, ok := token.(string)
		if !ok {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Token inválido", nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		role, err := jwtService.GetRoleByToken(tokenStr)
		if err != nil {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Error al obtener rol del token", nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		if !IsAdmin(role) {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Acceso denegado: se requiere rol de administrador", nil)
			ctx.AbortWithStatusJSON(http.StatusForbidden, response)
			return
		}

		ctx.Next()
	}
}

// AuthorizeAdminOrUser permite al administrador y al usuario común; deja fuera al instalador.
func AuthorizeAdminOrUser(jwtService service.JWTService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token, exists := ctx.Get("token")
		tokenStr, isText := token.(string)
		if !exists || !isText {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Token inválido", nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		role, err := jwtService.GetRoleByToken(tokenStr)
		if err != nil {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Error al obtener rol del token", nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		if !IsAdmin(role) && role != constants.ENUM_ROLE_USER {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Acceso denegado para este rol", nil)
			ctx.AbortWithStatusJSON(http.StatusForbidden, response)
			return
		}

		ctx.Next()
	}
}

// AuthorizeInstallerOrAdmin middleware verifies that the authenticated user has installer or admin role
func AuthorizeInstallerOrAdmin(jwtService service.JWTService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token, exists := ctx.Get("token")
		if !exists {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Token no encontrado en el contexto", nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		tokenStr, ok := token.(string)
		if !ok {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Token inválido", nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		role, err := jwtService.GetRoleByToken(tokenStr)
		if err != nil {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Error al obtener rol del token", nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		if !IsAdmin(role) && role != constants.ENUM_ROLE_INSTALLER {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Acceso denegado: se requiere rol de instalador o administrador", nil)
			ctx.AbortWithStatusJSON(http.StatusForbidden, response)
			return
		}

		ctx.Next()
	}
}

// IsAdmin incluye a super_admin: todo lo que puede un admin dentro de su tenant
// también lo puede el operador de la plataforma.
func IsAdmin(role string) bool {
	return role == constants.ENUM_ROLE_ADMIN || role == constants.ENUM_ROLE_SUPER_ADMIN
}

func IsSuperAdmin(role string) bool {
	return role == constants.ENUM_ROLE_SUPER_ADMIN
}

// AuthorizeSuperAdmin protege la gestión de la plataforma (tenants y sus reglas).
func AuthorizeSuperAdmin(jwtService service.JWTService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token, _ := ctx.Get("token")
		tokenStr, _ := token.(string)
		role, err := jwtService.GetRoleByToken(tokenStr)
		if err != nil || !IsSuperAdmin(role) {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, "Acceso denegado: se requiere rol de super administrador", nil)
			ctx.AbortWithStatusJSON(http.StatusForbidden, response)
			return
		}
		ctx.Next()
	}
}
