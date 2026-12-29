package middlewares

import (
	"net/http"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/user/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
)

// TenantFromToken aplica en rutas públicas el tenant de la sesión, si viene una válida.
func TenantFromToken(jwtService service.JWTService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		raw, found := strings.CutPrefix(ctx.GetHeader("Authorization"), "Bearer ")
		if !found {
			ctx.Next()
			return
		}
		// Un token vencido no debe impedir que la app consulte si tiene que actualizarse.
		if token, err := jwtService.ValidateToken(raw); err != nil || !token.Valid {
			ctx.Next()
			return
		}
		role, _ := jwtService.GetRoleByToken(raw)
		if role == constants.TOKEN_ROLE_PASSWORD_RESET {
			ctx.Next()
			return
		}
		tenantID, _ := jwtService.GetTenantIDByToken(raw)
		if !applyTokenTenant(ctx, tenantID, role) {
			return
		}
		ctx.Next()
	}
}

func Authenticate(jwtService service.JWTService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		authHeader := ctx.GetHeader("Authorization")

		if authHeader == "" {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, dto.MESSAGE_FAILED_TOKEN_NOT_FOUND, nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		if !strings.Contains(authHeader, "Bearer ") {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, dto.MESSAGE_FAILED_TOKEN_NOT_VALID, nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		authHeader = strings.Replace(authHeader, "Bearer ", "", -1)
		token, err := jwtService.ValidateToken(authHeader)
		if err != nil {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, dto.MESSAGE_FAILED_TOKEN_NOT_VALID, nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		if !token.Valid {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, dto.MESSAGE_FAILED_DENIED_ACCESS, nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		userId, err := jwtService.GetUserIDByToken(authHeader)
		if err != nil {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, err.Error(), nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		role, err := jwtService.GetRoleByToken(authHeader)
		if err == nil {
			ctx.Set("role", role)
		}
		if role == constants.TOKEN_ROLE_PASSWORD_RESET {
			response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, dto.MESSAGE_FAILED_TOKEN_NOT_VALID, nil)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, response)
			return
		}

		tenantID, _ := jwtService.GetTenantIDByToken(authHeader)
		if !applyTokenTenant(ctx, tenantID, role) {
			return
		}

		if claims, ok := token.Claims.(jwt.MapClaims); ok {
			if client, _ := claims["client"].(string); client != "" {
				ctx.Set(authz.ContextKeyClient, client)
			}
		}

		ctx.Set("token", authHeader)
		ctx.Set("user_id", userId)
		ctx.Next()
	}
}
