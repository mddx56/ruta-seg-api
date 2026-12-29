package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	authDto "github.com/Caknoooo/go-gin-clean-starter/modules/auth/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/validation"
	tenantDto "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/dto"
	tenantService "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/user/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

// authKnownErrors son los errores de negocio cuyo texto ya está escrito para el usuario final.
var authKnownErrors = []error{
	dto.ErrCreateUser, dto.ErrGetUserById, dto.ErrGetUserByEmail, dto.ErrEmailAlreadyExists, dto.ErrUpdateUser,
	dto.ErrUserNotFound, dto.ErrEmailNotFound, dto.ErrDeleteUser, dto.ErrTokenInvalid, dto.ErrTokenExpired,
	dto.ErrAccountAlreadyVerified, dto.ErrUsernameAlreadyExists, dto.ErrCurrentPasswordInvalid,
	authDto.ErrRefreshTokenNotFound, authDto.ErrRefreshTokenExpired, authDto.ErrInvalidCredentials,
	authDto.ErrPasswordResetToken, authDto.ErrUserBlocked, authDto.ErrUserDisabled, authDto.ErrLoginRateLimited,
	authDto.ErrLoginIdentifierRequired, authDto.ErrClientInvalid, authDto.ErrClientNotAllowed,
}

func friendly(err error) string {
	return utils.FriendlyError(err, authKnownErrors)
}

func formatValidationError(err error) string {
	return friendly(err)
}

type (
	AuthController interface {
		Register(ctx *gin.Context)
		Signup(ctx *gin.Context)
		Login(ctx *gin.Context)
		RefreshToken(ctx *gin.Context)
		Logout(ctx *gin.Context)
		Sessions(ctx *gin.Context)
		LogoutOthers(ctx *gin.Context)
		SendVerificationEmail(ctx *gin.Context)
		VerifyEmail(ctx *gin.Context)
		SendPasswordReset(ctx *gin.Context)
		ResetPassword(ctx *gin.Context)
		GoogleRedirect(ctx *gin.Context)
		GoogleCallback(ctx *gin.Context)
	}

	authController struct {
		authService    service.AuthService
		authValidation *validation.AuthValidation
		tenants        tenantService.TenantService
		db             *gorm.DB
		injector       *do.Injector
	}
)

func NewAuthController(injector *do.Injector, as service.AuthService) AuthController {
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	authValidation := validation.NewAuthValidation()
	return &authController{
		authService:    as,
		authValidation: authValidation,
		tenants:        do.MustInvoke[tenantService.TenantService](injector),
		db:             db,
		injector:       injector,
	}
}

// Register godoc
// @Summary      Register a new user
// @Description  Register a new user with the input payload
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        register  body      dto.UserCreateRequest  true  "Register Request"
// @Success      200       {object}  utils.Response
// @Failure      400       {object}  utils.Response
// @Router       /api/auth/register [post]
func (c *authController) Register(ctx *gin.Context) {
	// Not implemented - endpoint disabled for security reasons
	// var req dto.UserCreateRequest
	// if err := ctx.ShouldBind(&req); err != nil {
	// 	res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, utils.HumanizeBindingError(err), nil)
	// 	ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
	// 	return
	// }

	// // Validate request
	// if err := c.authValidation.ValidateRegisterRequest(req); err != nil {
	// 	res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, friendly(err), nil)
	// 	ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
	// 	return
	// }

	// result, err := c.authService.Register(ctx.Request.Context(), req)
	// if err != nil {
	// 	res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_REGISTER_USER, friendly(err), nil)
	// 	ctx.JSON(http.StatusBadRequest, res)
	// 	return
	// }

	// res := utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS_REGISTER_USER, result)
	// ctx.JSON(http.StatusOK, res)

	res := utils.BuildResponseFailed("Not implemented", "This endpoint is not available", nil)
	ctx.JSON(http.StatusNotImplemented, res)
}

// Signup godoc
// @Summary      Registro de usuario normal
// @Description  Registra un nuevo usuario con rol de usuario normal (sin autenticación requerida)
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        signup  body      dto.UserCreateRequest  true  "Signup Request"
// @Success      200     {object}  utils.Response
// @Failure      400     {object}  utils.Response
// @Router       /api/auth/signup [post]
func (c *authController) Signup(ctx *gin.Context) {
	var req dto.UserCreateRequest
	if err := ctx.ShouldBind(&req); err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, utils.HumanizeBindingError(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	if err := c.authValidation.ValidateRegisterRequest(req); err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, friendly(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	result, err := c.authService.Signup(ctx.Request.Context(), req)
	if err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_REGISTER_USER, friendly(err), nil)
		ctx.JSON(http.StatusBadRequest, res)
		return
	}

	res := utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS_REGISTER_USER, result)
	ctx.JSON(http.StatusOK, res)
}

// Login godoc
// @Summary      Login user
// @Description  Login user with email and password
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        login  body      dto.UserLoginRequest  true  "Login Request"
// @Success      200    {object}  utils.Response
// @Failure      400    {object}  utils.Response
// @Router       /api/auth/login [post]
func (c *authController) Login(ctx *gin.Context) {
	var req dto.UserLoginRequest
	if err := ctx.ShouldBind(&req); err != nil {
		response := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, utils.HumanizeBindingError(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, response)
		return
	}

	// Validate request
	if err := c.authValidation.ValidateLoginRequest(req); err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, friendly(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	result, err := c.authService.Login(ctx.Request.Context(), req)
	if err != nil {
		statusCode := http.StatusUnauthorized // 401 por defecto para credenciales inválidas
		switch {
		case errors.Is(err, authDto.ErrLoginRateLimited):
			statusCode = http.StatusTooManyRequests // 429
		case errors.Is(err, authDto.ErrUserBlocked), errors.Is(err, authDto.ErrUserDisabled):
			statusCode = http.StatusLocked // 423
		case errors.Is(err, authDto.ErrClientNotAllowed):
			statusCode = http.StatusForbidden
		case errors.Is(err, authDto.ErrClientInvalid):
			statusCode = http.StatusBadRequest
		}
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_LOGIN, friendly(err), nil)
		ctx.JSON(statusCode, res)
		return
	}

	c.attachSession(ctx, &result, true)

	res := utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS_LOGIN, result)
	ctx.JSON(http.StatusOK, res)
}

// RefreshToken godoc
// @Summary      Refresh access token
// @Description  Refresh access token using refresh token
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        refresh  body      dto.RefreshTokenRequest  true  "Refresh Token Request"
// @Success      200      {object}  utils.Response
// @Failure      400      {object}  utils.Response
// @Failure      401      {object}  utils.Response
// @Router       /api/auth/refresh [post]
func (c *authController) RefreshToken(ctx *gin.Context) {
	var req authDto.RefreshTokenRequest
	if err := ctx.ShouldBind(&req); err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, utils.HumanizeBindingError(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	result, err := c.authService.RefreshToken(ctx.Request.Context(), req)
	if err != nil {
		// 401 solo cuando la sesión de verdad terminó; una caída de base o de red debe poder reintentarse sin cerrar sesión.
		status := http.StatusInternalServerError
		if errors.Is(err, authDto.ErrRefreshTokenNotFound) || errors.Is(err, authDto.ErrRefreshTokenExpired) ||
			errors.Is(err, authDto.ErrUserBlocked) || errors.Is(err, authDto.ErrUserDisabled) {
			status = http.StatusUnauthorized
		}
		res := utils.BuildResponseFailed(authDto.MESSAGE_FAILED_REFRESH_TOKEN, friendly(err), nil)
		ctx.JSON(status, res)
		return
	}

	c.attachSession(ctx, &result, false)

	res := utils.BuildResponseSuccess(authDto.MESSAGE_SUCCESS_REFRESH_TOKEN, result)
	ctx.JSON(http.StatusOK, res)
}

// Logout godoc
// @Summary      Logout user
// @Description  Logout user and invalidate token
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  utils.Response
// @Failure      400  {object}  utils.Response
// @Router       /api/auth/logout [post]
func (c *authController) Logout(ctx *gin.Context) {
	userId := ctx.MustGet("user_id").(string)

	err := c.authService.Logout(ctx.Request.Context(), userId)
	if err != nil {
		res := utils.BuildResponseFailed(authDto.MESSAGE_FAILED_LOGOUT, friendly(err), nil)
		ctx.JSON(http.StatusBadRequest, res)
		return
	}

	res := utils.BuildResponseSuccess(authDto.MESSAGE_SUCCESS_LOGOUT, nil)
	ctx.JSON(http.StatusOK, res)
}

// Sessions godoc
// @Summary      Sesiones abiertas
// @Description  Cantidad de sesiones abiertas del usuario y la fecha del último inicio de sesión
// @Tags         auth
// @Produce      json
// @Success      200  {object}  utils.Response
// @Router       /api/auth/sessions [get]
func (c *authController) Sessions(ctx *gin.Context) {
	userId := ctx.MustGet("user_id").(string)

	result, err := c.authService.Sessions(ctx.Request.Context(), userId)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("No pudimos consultar tus sesiones", friendly(err), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("Sesiones consultadas", result))
}

// LogoutOthers godoc
// @Summary      Cerrar las demás sesiones
// @Description  Revoca los refresh token del usuario salvo el de esta sesión
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request  body  authDto.LogoutOthersRequest  true  "Refresh token de esta sesión"
// @Success      200  {object}  utils.Response
// @Router       /api/auth/sessions/others [delete]
func (c *authController) LogoutOthers(ctx *gin.Context) {
	userId := ctx.MustGet("user_id").(string)

	var req authDto.LogoutOthersRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("No pudimos cerrar las demás sesiones", utils.HumanizeBindingError(err), nil))
		return
	}

	if err := c.authService.LogoutOthers(ctx.Request.Context(), userId, req.RefreshToken); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.BuildResponseFailed("No pudimos cerrar las demás sesiones", friendly(err), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("Cerraste las demás sesiones", nil))
}

// SendVerificationEmail godoc
// @Summary      Send verification email
// @Description  Send verification email to user
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        email  body      dto.SendVerificationEmailRequest  true  "Send Verification Email Request"
// @Success      200    {object}  utils.Response
// @Failure      400    {object}  utils.Response
// @Router       /api/auth/send-verification-email [post]
func (c *authController) SendVerificationEmail(ctx *gin.Context) {
	var req dto.SendVerificationEmailRequest
	if err := ctx.ShouldBind(&req); err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, utils.HumanizeBindingError(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	err := c.authService.SendVerificationEmail(ctx.Request.Context(), req)
	if err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_PROSES_REQUEST, friendly(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	res := utils.BuildResponseSuccess(dto.MESSAGE_SEND_VERIFICATION_EMAIL_SUCCESS, nil)
	ctx.JSON(http.StatusOK, res)
}

// VerifyEmail godoc
// @Summary      Verify email
// @Description  Verify user email
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        verify  body      dto.VerifyEmailRequest  true  "Verify Email Request"
// @Success      200     {object}  utils.Response
// @Failure      400     {object}  utils.Response
// @Router       /api/auth/verify-email [post]
func (c *authController) VerifyEmail(ctx *gin.Context) {
	var req dto.VerifyEmailRequest
	if err := ctx.ShouldBind(&req); err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, utils.HumanizeBindingError(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	result, err := c.authService.VerifyEmail(ctx.Request.Context(), req)
	if err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_VERIFY_EMAIL, friendly(err), nil)
		ctx.JSON(http.StatusBadRequest, res)
		return
	}

	res := utils.BuildResponseSuccess(dto.MESSAGE_SUCCESS_VERIFY_EMAIL, result)
	ctx.JSON(http.StatusOK, res)
}

// SendPasswordReset godoc
// @Summary      Send password reset email
// @Description  Send password reset email to user
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        email  body      dto.SendPasswordResetRequest  true  "Send Password Reset Request"
// @Success      200    {object}  utils.Response
// @Failure      400    {object}  utils.Response
// @Router       /api/auth/send-password-reset [post]
func (c *authController) SendPasswordReset(ctx *gin.Context) {
	var req authDto.SendPasswordResetRequest
	if err := ctx.ShouldBind(&req); err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, utils.HumanizeBindingError(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	err := c.authService.SendPasswordReset(ctx.Request.Context(), req)
	if err != nil {
		res := utils.BuildResponseFailed(authDto.MESSAGE_FAILED_SEND_PASSWORD_RESET, friendly(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	res := utils.BuildResponseSuccess(authDto.MESSAGE_SUCCESS_SEND_PASSWORD_RESET, nil)
	ctx.JSON(http.StatusOK, res)
}

// ResetPassword godoc
// @Summary      Reset password
// @Description  Reset user password
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        reset  body      dto.ResetPasswordRequest  true  "Reset Password Request"
// @Success      200    {object}  utils.Response
// @Failure      400    {object}  utils.Response
// @Router       /api/auth/reset-password [post]
func (c *authController) ResetPassword(ctx *gin.Context) {
	var req authDto.ResetPasswordRequest
	if err := ctx.ShouldBind(&req); err != nil {
		res := utils.BuildResponseFailed(dto.MESSAGE_FAILED_GET_DATA_FROM_BODY, utils.HumanizeBindingError(err), nil)
		ctx.AbortWithStatusJSON(http.StatusBadRequest, res)
		return
	}

	err := c.authService.ResetPassword(ctx.Request.Context(), req)
	if err != nil {
		res := utils.BuildResponseFailed(authDto.MESSAGE_FAILED_RESET_PASSWORD, friendly(err), nil)
		ctx.JSON(http.StatusBadRequest, res)
		return
	}

	res := utils.BuildResponseSuccess(authDto.MESSAGE_SUCCESS_RESET_PASSWORD, nil)
	ctx.JSON(http.StatusOK, res)
}

const oauthTenantCookie = "oauth_tenant"

// GoogleRedirect godoc
// @Summary      Iniciar login con Google
// @Description  Redirige al usuario al consent screen de Google OAuth
// @Tags         auth
// @Success      307
// @Router       /api/auth/google [get]
func (c *authController) GoogleRedirect(ctx *gin.Context) {
	if !c.googleLoginEnabled(ctx.Request.Context()) {
		renderOAuthResult(ctx, http.StatusForbidden, googleAuthError(tenantDto.ErrGoogleDisabled.Error()))
		return
	}
	state := uuid.New().String()
	ctx.SetCookie("oauth_state", state, 300, "/", "", false, true)
	// El callback lo dispara Google sin indicar tenant: se recuerda el de este inicio (?tenant=slug).
	if tenantID, ok := tenant.FromContext(ctx.Request.Context()); ok {
		ctx.SetCookie(oauthTenantCookie, tenantID.String(), 300, "/", "", false, true)
	}
	url := c.authService.GoogleGetAuthURL(state)
	ctx.Redirect(http.StatusTemporaryRedirect, url)
}

func (c *authController) googleLoginEnabled(reqCtx context.Context) bool {
	settings, err := c.tenants.Settings(reqCtx)
	return err == nil && settings.Auth.IsGoogleLoginEnabled()
}

func googleAuthError(message string) map[string]any {
	return map[string]any{"type": "google_auth", "error": true, "message": message}
}

// renderOAuthResult responde dentro del popup de OAuth: avisa a la ventana que lo abrió y se cierra.
func renderOAuthResult(ctx *gin.Context, status int, payload any) {
	b, _ := json.Marshal(payload)
	html := fmt.Sprintf(`<!DOCTYPE html><html><body><script>
window.opener && window.opener.postMessage(%s, '*');
window.close();
</script></body></html>`, string(b))
	ctx.Data(status, "text/html; charset=utf-8", []byte(html))
}

// GoogleCallback godoc
// @Summary      Callback de Google OAuth
// @Description  Procesa el codigo de Google, crea o busca el usuario y retorna tokens JWT
// @Tags         auth
// @Produce      json
// @Param        code   query     string  true  "Authorization code de Google"
// @Param        state  query     string  true  "State para validacion CSRF"
// @Success      200    {object}  utils.Response
// @Failure      400    {object}  utils.Response
// @Router       /api/auth/google/callback [get]
func (c *authController) GoogleCallback(ctx *gin.Context) {
	cookieState, err := ctx.Cookie("oauth_state")
	if err != nil || cookieState != ctx.Query("state") {
		renderOAuthResult(ctx, http.StatusOK, googleAuthError("estado OAuth invalido"))
		return
	}

	code := ctx.Query("code")
	if code == "" {
		renderOAuthResult(ctx, http.StatusOK, googleAuthError("codigo OAuth faltante"))
		return
	}

	callbackCtx := ctx.Request.Context()
	if rawTenantID, cookieErr := ctx.Cookie(oauthTenantCookie); cookieErr == nil {
		if tenantID, parseErr := uuid.Parse(rawTenantID); parseErr == nil {
			callbackCtx = tenant.WithTenant(callbackCtx, tenantID)
		}
	}
	// La cookie la controla el cliente: se vuelve a validar el tenant que trae.
	if !c.googleLoginEnabled(callbackCtx) {
		renderOAuthResult(ctx, http.StatusForbidden, googleAuthError(tenantDto.ErrGoogleDisabled.Error()))
		return
	}

	result, err := c.authService.GoogleCallback(callbackCtx, code)
	if err != nil {
		renderOAuthResult(ctx, http.StatusOK, googleAuthError(friendly(err)))
		return
	}

	renderOAuthResult(ctx, http.StatusOK, map[string]any{
		"type":          "google_auth",
		"access_token":  result.AccessToken,
		"refresh_token": result.RefreshToken,
		"user":          result.User,
		"app":           result.App,
		"tenant":        result.Tenant,
	})
}
