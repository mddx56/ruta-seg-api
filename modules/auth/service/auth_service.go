package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	appDto "github.com/Caknoooo/go-gin-clean-starter/modules/app_version/dto"
	appRepo "github.com/Caknoooo/go-gin-clean-starter/modules/app_version/repository"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/dto"
	authRepo "github.com/Caknoooo/go-gin-clean-starter/modules/auth/repository"
	userDto "github.com/Caknoooo/go-gin-clean-starter/modules/user/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/user/repository"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/helpers"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"gorm.io/gorm"
)

const loginMaxAttempts = 5

func generateOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(9000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%04d", n.Int64()+1000), nil
}

func loginAttemptsKey(identifier string) string {
	return "login:attempts:" + strings.ToLower(identifier)
}

type AuthService interface {
	Register(ctx context.Context, req userDto.UserCreateRequest) (userDto.UserResponse, error)
	Signup(ctx context.Context, req userDto.UserCreateRequest) (userDto.UserResponse, error)
	Login(ctx context.Context, req userDto.UserLoginRequest) (dto.TokenResponse, error)
	RefreshToken(ctx context.Context, req dto.RefreshTokenRequest) (dto.TokenResponse, error)
	Logout(ctx context.Context, userId string) error
	Sessions(ctx context.Context, userId string) (dto.SessionsResponse, error)
	LogoutOthers(ctx context.Context, userId string, keepToken string) error
	SendVerificationEmail(ctx context.Context, req userDto.SendVerificationEmailRequest) error
	VerifyEmail(ctx context.Context, req userDto.VerifyEmailRequest) (userDto.VerifyEmailResponse, error)
	SendPasswordReset(ctx context.Context, req dto.SendPasswordResetRequest) error
	ResetPassword(ctx context.Context, req dto.ResetPasswordRequest) error
	GoogleGetAuthURL(state string) string
	GoogleCallback(ctx context.Context, code string) (dto.TokenResponse, error)
}

type authService struct {
	userRepository         repository.UserRepository
	refreshTokenRepository authRepo.RefreshTokenRepository
	appVersionRepository   appRepo.AppVersionRepository
	jwtService             JWTService
	redis                  redisProvider.RedisService
	db                     *gorm.DB
	googleOAuthConfig      *oauth2.Config
}

func NewAuthService(
	userRepo repository.UserRepository,
	refreshTokenRepo authRepo.RefreshTokenRepository,
	appVersionRepo appRepo.AppVersionRepository,
	jwtService JWTService,
	redis redisProvider.RedisService,
	db *gorm.DB,
) AuthService {
	googleConfig := &oauth2.Config{
		ClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		RedirectURL:  os.Getenv("GOOGLE_REDIRECT_URL"),
		Scopes: []string{
			"https://www.googleapis.com/auth/userinfo.email",
			"https://www.googleapis.com/auth/userinfo.profile",
		},
		Endpoint: google.Endpoint,
	}

	return &authService{
		userRepository:         userRepo,
		refreshTokenRepository: refreshTokenRepo,
		appVersionRepository:   appVersionRepo,
		jwtService:             jwtService,
		redis:                  redis,
		db:                     db,
		googleOAuthConfig:      googleConfig,
	}
}

func (s *authService) GoogleGetAuthURL(state string) string {
	return s.googleOAuthConfig.AuthCodeURL(state, oauth2.AccessTypeOnline)
}

func (s *authService) generateUniqueUsername(ctx context.Context, name string) string {
	reg := regexp.MustCompile(`[^a-z0-9]`)
	base := reg.ReplaceAllString(strings.ToLower(strings.ReplaceAll(name, " ", "")), "")
	if len(base) < 4 {
		base = "user" + base
	}
	if len(base) > 16 {
		base = base[:16]
	}
	for {
		candidate := base + uuid.New().String()[:4]
		_, exists, _ := s.userRepository.CheckUsername(ctx, s.db, candidate)
		if !exists {
			return candidate
		}
	}
}

func (s *authService) GoogleCallback(ctx context.Context, code string) (dto.TokenResponse, error) {
	oauthToken, err := s.googleOAuthConfig.Exchange(ctx, code)
	if err != nil {
		return dto.TokenResponse{}, errors.New("fallo al intercambiar codigo de Google")
	}

	client := s.googleOAuthConfig.Client(ctx, oauthToken)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		return dto.TokenResponse{}, errors.New("fallo al obtener informacion del usuario de Google")
	}
	defer resp.Body.Close()

	var gUser struct {
		ID            string `json:"id"`
		Email         string `json:"email"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
		VerifiedEmail bool   `json:"verified_email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gUser); err != nil {
		return dto.TokenResponse{}, errors.New("fallo al procesar informacion de Google")
	}

	var user entities.User

	// 1. Buscar por google_id (más confiable)
	user, err = s.userRepository.GetUserByGoogleID(ctx, s.db, gUser.ID)
	if err != nil {
		// 2. Buscar por email
		existingUser, isExist, emailErr := s.userRepository.CheckEmail(ctx, s.db, gUser.Email)
		if emailErr != nil && emailErr != gorm.ErrRecordNotFound {
			return dto.TokenResponse{}, emailErr
		}

		if isExist {
			// Vincular google_id a la cuenta existente
			if linkErr := s.userRepository.UpdateGoogleID(ctx, s.db, existingUser.ID.String(), gUser.ID); linkErr != nil {
				return dto.TokenResponse{}, linkErr
			}
			user = existingUser
		} else {
			// 3. Crear nuevo usuario
			username := s.generateUniqueUsername(ctx, gUser.Name)
			newUser := entities.User{
				ID:         uuid.New(),
				Name:       gUser.Name,
				Username:   &username,
				Email:      userDto.NormalizeEmail(gUser.Email),
				Password:   "",
				Role:       constants.ENUM_ROLE_USER,
				ImageUrl:   gUser.Picture,
				IsVerified: gUser.VerifiedEmail,
				GoogleID:   &gUser.ID,
			}
			user, err = s.userRepository.Register(ctx, s.db, newUser)
			if err != nil {
				return dto.TokenResponse{}, err
			}
		}
	}

	if !user.Status {
		return dto.TokenResponse{}, dto.ErrUserDisabled
	}
	if user.IsBlocked {
		return dto.TokenResponse{}, dto.ErrUserBlocked
	}

	accessToken := s.jwtService.GenerateAccessToken(user.ID.String(), user.Role, user.TenantID.String())
	refreshTokenString, expiresAt := s.jwtService.GenerateRefreshToken()

	refreshTokenEntity := entities.RefreshToken{
		ID:        uuid.New(),
		UserID:    user.ID,
		Token:     refreshTokenString,
		ExpiresAt: expiresAt,
	}
	_, err = s.refreshTokenRepository.Create(ctx, s.db, refreshTokenEntity)
	if err != nil {
		return dto.TokenResponse{}, err
	}

	var appResponse *appDto.AppVersionResponse
	appVersion, err := s.appVersionRepository.GetLatestVersion(ctx, s.db)
	if err == nil {
		appResponse = &appDto.AppVersionResponse{
			AppId:                appVersion.AppId,
			VersionName:          appVersion.VersionName,
			VersionCode:          appVersion.VersionCode,
			UrlPlaystore:         appVersion.UrlPlaystore,
			UrlApplestore:        appVersion.UrlApplestore,
			FechaRelease:         appVersion.FechaRelease,
			MiniSupportedVersion: appVersion.MiniSupportedVersion,
			IsForceUpdate:        appVersion.IsForceUpdate,
			Plataform:            appVersion.Plataform,
			CreatedAt:            appVersion.CreatedAt,
			UpdatedAt:            appVersion.UpdatedAt,
		}
	}

	return dto.TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshTokenString,
		User: userDto.UserResponse{
			ID:          user.ID.String(),
			Name:        user.Name,
			Username:    user.Username,
			Email:       user.Email,
			TelpNumber:  user.TelpNumber,
			Role:        user.Role,
			RoleLiteral: constants.RoleLiteral(user.Role),
			ImageUrl:    user.ImageUrl,
			IsVerified:  user.IsVerified,
			IsBlocked:   user.IsBlocked,
			Status:      user.Status,
		},
		App: appResponse,
	}, nil
}

// checkLoginRateLimit devuelve ErrLoginRateLimited si la clave superó el umbral.
// Ante cualquier error de Redis falla abierto (no bloquea al usuario).
func (s *authService) checkLoginRateLimit(ctx context.Context, key string) error {
	if s.redis == nil {
		return nil
	}
	count, exists, err := s.redis.GetInt(ctx, key)
	if err != nil {
		log.Printf("[rate-limit] error al consultar Redis: %v", err)
		return nil
	}
	if exists && count >= loginMaxAttempts {
		return dto.ErrLoginRateLimited
	}
	return nil
}

// incrementLoginAttempts registra un intento fallido con ventana deslizante de 15 min.
func (s *authService) incrementLoginAttempts(ctx context.Context, key string) {
	if s.redis == nil {
		return
	}
	if _, err := s.redis.IncrWithTTL(ctx, key, 15*time.Minute); err != nil {
		log.Printf("[rate-limit] error al incrementar intentos en Redis: %v", err)
	}
}

func (s *authService) Register(ctx context.Context, req userDto.UserCreateRequest) (userDto.UserResponse, error) {
	req.Username = userDto.NormalizeOptionalUsername(req.Username)
	req.Email = userDto.NormalizeEmail(req.Email)
	if req.Username != nil {
		if _, usernameTaken, usernameErr := s.userRepository.CheckUsername(ctx, s.db, *req.Username); usernameErr != nil && usernameErr != gorm.ErrRecordNotFound {
			return userDto.UserResponse{}, usernameErr
		} else if usernameTaken {
			return userDto.UserResponse{}, userDto.ErrUsernameAlreadyExists
		}
	}

	_, isExist, err := s.userRepository.CheckEmail(ctx, s.db, req.Email)
	if err != nil && err != gorm.ErrRecordNotFound {
		return userDto.UserResponse{}, err
	}

	if isExist {
		return userDto.UserResponse{}, userDto.ErrEmailAlreadyExists
	}

	user := entities.User{
		ID:         uuid.New(),
		Name:       req.Name,
		Username:   req.Username,
		Email:      req.Email,
		TelpNumber: req.TelpNumber,
		Password:   req.Password,
		Role:       constants.ENUM_ROLE_ADMIN,
		IsVerified: false,
	}

	createdUser, err := s.userRepository.Register(ctx, s.db, user)
	if err != nil {
		return userDto.UserResponse{}, err
	}

	return userDto.UserResponse{
		ID:          createdUser.ID.String(),
		Name:        createdUser.Name,
		Username:    createdUser.Username,
		Email:       createdUser.Email,
		TelpNumber:  createdUser.TelpNumber,
		Role:        createdUser.Role,
		RoleLiteral: constants.RoleLiteral(createdUser.Role),
		ImageUrl:    createdUser.ImageUrl,
		IsVerified:  createdUser.IsVerified,
		IsBlocked:   createdUser.IsBlocked,
	}, nil
}

func (s *authService) Signup(ctx context.Context, req userDto.UserCreateRequest) (userDto.UserResponse, error) {
	req.Username = userDto.NormalizeOptionalUsername(req.Username)
	req.Email = userDto.NormalizeEmail(req.Email)
	if req.Username != nil {
		if _, usernameTaken, usernameErr := s.userRepository.CheckUsername(ctx, s.db, *req.Username); usernameErr != nil && usernameErr != gorm.ErrRecordNotFound {
			return userDto.UserResponse{}, usernameErr
		} else if usernameTaken {
			return userDto.UserResponse{}, userDto.ErrUsernameAlreadyExists
		}
	}

	_, isExist, err := s.userRepository.CheckEmail(ctx, s.db, req.Email)
	if err != nil && err != gorm.ErrRecordNotFound {
		return userDto.UserResponse{}, err
	}
	if isExist {
		return userDto.UserResponse{}, userDto.ErrEmailAlreadyExists
	}

	user := entities.User{
		ID:         uuid.New(),
		Name:       req.Name,
		Username:   req.Username,
		Email:      req.Email,
		TelpNumber: req.TelpNumber,
		Password:   req.Password,
		Role:       constants.ENUM_ROLE_USER,
		IsVerified: false,
	}

	createdUser, err := s.userRepository.Register(ctx, s.db, user)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if strings.Contains(pgErr.ConstraintName, "username") {
				return userDto.UserResponse{}, userDto.ErrUsernameAlreadyExists
			}
			if strings.Contains(pgErr.ConstraintName, "email") {
				return userDto.UserResponse{}, userDto.ErrEmailAlreadyExists
			}
		}
		return userDto.UserResponse{}, err
	}

	return userDto.UserResponse{
		ID:          createdUser.ID.String(),
		Name:        createdUser.Name,
		Username:    createdUser.Username,
		Email:       createdUser.Email,
		TelpNumber:  createdUser.TelpNumber,
		Role:        createdUser.Role,
		RoleLiteral: constants.RoleLiteral(createdUser.Role),
		ImageUrl:    createdUser.ImageUrl,
		IsVerified:  createdUser.IsVerified,
		IsBlocked:   createdUser.IsBlocked,
	}, nil
}

func (s *authService) Login(ctx context.Context, req userDto.UserLoginRequest) (dto.TokenResponse, error) {
	identifier := ""
	if req.Email != nil && *req.Email != "" {
		identifier = strings.TrimSpace(*req.Email)
	} else if req.Username != nil && *req.Username != "" {
		identifier = strings.TrimSpace(*req.Username)
	}

	key := loginAttemptsKey(identifier)

	// Verificar rate limit antes de tocar la base de datos
	if err := s.checkLoginRateLimit(ctx, key); err != nil {
		return dto.TokenResponse{}, err
	}

	user, err := s.userRepository.GetUserByUsernameOrEmail(ctx, s.db, identifier)
	if err != nil {
		s.incrementLoginAttempts(ctx, key)
		return dto.TokenResponse{}, userDto.ErrUserNotFound
	}

	if !user.Status {
		return dto.TokenResponse{}, dto.ErrUserDisabled
	}

	if user.IsBlocked {
		return dto.TokenResponse{}, dto.ErrUserBlocked
	}

	isValid, err := helpers.CheckPassword(user.Password, []byte(req.Password))
	if err != nil || !isValid {
		s.incrementLoginAttempts(ctx, key)
		return dto.TokenResponse{}, dto.ErrInvalidCredentials
	}

	// Login exitoso → limpiar contador
	if s.redis != nil {
		if err := s.redis.Delete(ctx, key); err != nil {
			log.Printf("[rate-limit] error al limpiar intentos en Redis: %v", err)
		}
	}

	client, err := s.allowedClient(ctx, user, req.Client)
	if err != nil {
		return dto.TokenResponse{}, err
	}

	accessToken := s.jwtService.GenerateAccessTokenForClient(user.ID.String(), user.Role, user.TenantID.String(), client)
	refreshTokenString, expiresAt := s.jwtService.GenerateRefreshToken()

	refreshToken := entities.RefreshToken{
		ID:        uuid.New(),
		UserID:    user.ID,
		Token:     refreshTokenString,
		ExpiresAt: expiresAt,
		Client:    client,
	}

	_, err = s.refreshTokenRepository.Create(ctx, s.db, refreshToken)
	if err != nil {
		return dto.TokenResponse{}, err
	}

	var appResponse *appDto.AppVersionResponse
	appVersion, err := s.appVersionRepository.GetLatestVersion(ctx, s.db)
	if err == nil {
		appResponse = &appDto.AppVersionResponse{
			AppId:                appVersion.AppId,
			VersionName:          appVersion.VersionName,
			VersionCode:          appVersion.VersionCode,
			UrlPlaystore:         appVersion.UrlPlaystore,
			UrlApplestore:        appVersion.UrlApplestore,
			FechaRelease:         appVersion.FechaRelease,
			MiniSupportedVersion: appVersion.MiniSupportedVersion,
			IsForceUpdate:        appVersion.IsForceUpdate,
			Plataform:            appVersion.Plataform,
			CreatedAt:            appVersion.CreatedAt,
			UpdatedAt:            appVersion.UpdatedAt,
		}
	}

	return dto.TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshTokenString,
		User: userDto.UserResponse{
			ID:          user.ID.String(),
			Name:        user.Name,
			Username:    user.Username,
			Email:       user.Email,
			TelpNumber:  user.TelpNumber,
			Role:        user.Role,
			RoleLiteral: constants.RoleLiteral(user.Role),
			ImageUrl:    user.ImageUrl,
			IsVerified:  user.IsVerified,
			IsBlocked:   user.IsBlocked,
			Status:      user.Status,
		},
		App:      appResponse,
		Client:   client,
		TenantID: user.TenantID.String(),
	}, nil
}

// allowedClient normaliza el cliente de la sesión y exige que el rol del usuario tenga el permiso de iniciar sesión en él.
func (s *authService) allowedClient(ctx context.Context, user entities.User, requested string) (string, error) {
	client := authz.Client(strings.ToLower(strings.TrimSpace(requested)))
	switch client {
	case "":
		client = authz.ClientWeb
	case authz.ClientWeb, authz.ClientMobile:
	default:
		return "", dto.ErrClientInvalid
	}

	authorizer := authz.Default()
	if authorizer == nil {
		return string(client), nil
	}
	effective, err := authorizer.Effective(ctx, user.ID, user.TenantID, client)
	if err != nil {
		return "", err
	}
	if _, ok := effective.Allows(authz.SessionPermission(client)); !ok {
		return "", dto.ErrClientNotAllowed
	}
	return string(client), nil
}

// refreshGraceWindow permite repetir un refresh con el token recién rotado (respuesta perdida, otra pestaña, reintento de red) sin cerrar la sesión.
const refreshGraceWindow = time.Minute

func refreshGraceKey(token string) string { return "auth:rt:grace:" + token }

func (s *authService) RefreshToken(ctx context.Context, req dto.RefreshTokenRequest) (dto.TokenResponse, error) {
	// El refresh token es la credencial y el cliente puede no mandar X-Tenant:
	// se busca sin filtro y el tenant sale del usuario dueño del token.
	platformCtx := tenant.WithPlatformScope(ctx)
	refreshToken, err := s.refreshTokenRepository.FindByToken(platformCtx, s.db, req.RefreshToken)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.TokenResponse{}, err
		}
		return s.refreshWithinGrace(platformCtx, req.RefreshToken)
	}

	if !refreshToken.User.Status {
		return dto.TokenResponse{}, dto.ErrUserDisabled
	}

	if refreshToken.User.IsBlocked {
		return dto.TokenResponse{}, dto.ErrUserBlocked
	}

	newRefreshTokenString, expiresAt := s.jwtService.GenerateRefreshToken()
	if newRefreshTokenString == "" {
		return dto.TokenResponse{}, errors.New("no se pudo generar el refresh token")
	}

	newRefreshToken := entities.RefreshToken{
		ID:        uuid.New(),
		UserID:    refreshToken.UserID,
		Token:     newRefreshTokenString,
		ExpiresAt: expiresAt,
		Client:    refreshToken.Client,
	}

	// Se crea el sucesor antes de borrar el viejo: si algo falla en el medio, el cliente conserva un token válido.
	if _, err = s.refreshTokenRepository.Create(ctx, s.db, newRefreshToken); err != nil {
		return dto.TokenResponse{}, err
	}

	if err = s.refreshTokenRepository.DeleteByToken(ctx, s.db, req.RefreshToken); err != nil {
		log.Printf("[auth] no se pudo borrar el refresh token rotado: %v", err)
	}

	if s.redis != nil {
		if err := s.redis.Set(ctx, refreshGraceKey(req.RefreshToken), newRefreshTokenString, refreshGraceWindow); err != nil {
			log.Printf("[auth] no se pudo guardar la ventana de gracia del refresh: %v", err)
		}
	}

	return s.buildRefreshResponse(ctx, refreshToken, newRefreshTokenString), nil
}

// refreshWithinGrace atiende un refresh con un token ya rotado: si su sucesor sigue vigente devuelve un access token nuevo y ese mismo sucesor, sin rotar otra vez.
func (s *authService) refreshWithinGrace(ctx context.Context, oldToken string) (dto.TokenResponse, error) {
	if s.redis == nil {
		return dto.TokenResponse{}, dto.ErrRefreshTokenNotFound
	}
	successor, err := s.redis.Get(ctx, refreshGraceKey(oldToken))
	if err != nil || successor == "" {
		return dto.TokenResponse{}, dto.ErrRefreshTokenNotFound
	}
	current, err := s.refreshTokenRepository.FindByToken(ctx, s.db, successor)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.TokenResponse{}, dto.ErrRefreshTokenNotFound
		}
		return dto.TokenResponse{}, err
	}
	if !current.User.Status {
		return dto.TokenResponse{}, dto.ErrUserDisabled
	}
	if current.User.IsBlocked {
		return dto.TokenResponse{}, dto.ErrUserBlocked
	}
	return s.buildRefreshResponse(ctx, current, successor), nil
}

func (s *authService) buildRefreshResponse(ctx context.Context, refreshToken entities.RefreshToken, newRefreshTokenString string) dto.TokenResponse {
	client := refreshToken.Client
	if client == "" {
		client = string(authz.ClientWeb)
	}
	accessToken := s.jwtService.GenerateAccessTokenForClient(refreshToken.UserID.String(), refreshToken.User.Role, refreshToken.User.TenantID.String(), client)

	var appResponse *appDto.AppVersionResponse
	appVersion, err := s.appVersionRepository.GetLatestVersion(ctx, s.db)
	if err == nil {
		appResponse = &appDto.AppVersionResponse{
			AppId:                appVersion.AppId,
			VersionName:          appVersion.VersionName,
			VersionCode:          appVersion.VersionCode,
			UrlPlaystore:         appVersion.UrlPlaystore,
			UrlApplestore:        appVersion.UrlApplestore,
			FechaRelease:         appVersion.FechaRelease,
			MiniSupportedVersion: appVersion.MiniSupportedVersion,
			IsForceUpdate:        appVersion.IsForceUpdate,
			Plataform:            appVersion.Plataform,
			CreatedAt:            appVersion.CreatedAt,
			UpdatedAt:            appVersion.UpdatedAt,
		}
	}

	return dto.TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: newRefreshTokenString,
		User: userDto.UserResponse{
			ID:          refreshToken.User.ID.String(),
			Name:        refreshToken.User.Name,
			Username:    refreshToken.User.Username,
			Email:       refreshToken.User.Email,
			TelpNumber:  refreshToken.User.TelpNumber,
			Role:        refreshToken.User.Role,
			RoleLiteral: constants.RoleLiteral(refreshToken.User.Role),
			ImageUrl:    refreshToken.User.ImageUrl,
			IsVerified:  refreshToken.User.IsVerified,
			IsBlocked:   refreshToken.User.IsBlocked,
			Status:      refreshToken.User.Status,
		},
		App:      appResponse,
		Client:   client,
		TenantID: refreshToken.User.TenantID.String(),
	}
}

func (s *authService) Logout(ctx context.Context, userId string) error {
	return s.refreshTokenRepository.DeleteByUserID(ctx, s.db, userId)
}

func (s *authService) Sessions(ctx context.Context, userId string) (dto.SessionsResponse, error) {
	summary, err := s.refreshTokenRepository.SessionSummary(ctx, s.db, userId)
	if err != nil {
		return dto.SessionsResponse{}, err
	}
	return dto.SessionsResponse{ActiveSessions: summary.ActiveSessions, LastLoginAt: summary.LastLoginAt}, nil
}

// LogoutOthers cierra las demás sesiones. Los access token ya emitidos siguen valiendo hasta que venzan (4 h), pero no pueden renovarse.
func (s *authService) LogoutOthers(ctx context.Context, userId string, keepToken string) error {
	return s.refreshTokenRepository.DeleteOthers(ctx, s.db, userId, keepToken)
}

func (s *authService) SendVerificationEmail(ctx context.Context, req userDto.SendVerificationEmailRequest) error {
	user, err := s.userRepository.GetUserByEmail(ctx, s.db, req.Email)
	if err != nil {
		return userDto.ErrEmailNotFound
	}

	if user.IsVerified {
		return userDto.ErrAccountAlreadyVerified
	}

	if s.redis == nil {
		return errors.New("servicio de verificación no disponible")
	}

	otp, err := generateOTP()
	if err != nil {
		return err
	}

	key := "otp:verification:" + userDto.NormalizeEmail(req.Email)
	if err := s.redis.Set(ctx, key, otp, 10*time.Minute); err != nil {
		return err
	}

	subject := "Ruta Segura — Verificación de correo electrónico"
	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="es">
<body style="font-family:Arial,sans-serif;background:#f4f4f4;margin:0;padding:0;">
  <table width="100%%" cellpadding="0" cellspacing="0" style="padding:40px 0;">
    <tr>
      <td align="center">
        <table width="480" cellpadding="0" cellspacing="0" style="background:#ffffff;border-radius:8px;padding:40px;box-shadow:0 2px 8px rgba(0,0,0,0.08);">
          <tr>
            <td style="text-align:center;padding-bottom:24px;">
              <h2 style="color:#1a1a1a;margin:0;">Ruta Segura</h2>
            </td>
          </tr>
          <tr>
            <td style="color:#333333;font-size:15px;line-height:1.6;">
              <p>Hola <strong>%s</strong>,</p>
              <p>Tu código de verificación de correo electrónico es:</p>
              <div style="text-align:center;margin:32px 0;">
                <span style="font-size:40px;font-weight:bold;letter-spacing:12px;color:#1a1a1a;">%s</span>
              </div>
              <p style="color:#888888;font-size:13px;">Este código expira en <strong>10 minutos</strong>.<br>Si no solicitaste esto, ignora este mensaje.</p>
            </td>
          </tr>
          <tr>
            <td style="padding-top:32px;border-top:1px solid #eeeeee;text-align:center;color:#aaaaaa;font-size:12px;">
              Equipo Ruta Segura
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`, user.Name, otp)

	return utils.SendMail(user.Email, subject, body)
}

func (s *authService) VerifyEmail(ctx context.Context, req userDto.VerifyEmailRequest) (userDto.VerifyEmailResponse, error) {
	if s.redis == nil {
		return userDto.VerifyEmailResponse{}, errors.New("servicio de verificación no disponible")
	}

	key := "otp:verification:" + userDto.NormalizeEmail(req.Email)
	storedOTP, err := s.redis.Get(ctx, key)
	if err != nil {
		return userDto.VerifyEmailResponse{}, userDto.ErrTokenInvalid
	}

	if storedOTP != req.OTP {
		return userDto.VerifyEmailResponse{}, userDto.ErrTokenInvalid
	}

	user, err := s.userRepository.GetUserByEmail(ctx, s.db, req.Email)
	if err != nil {
		return userDto.VerifyEmailResponse{}, userDto.ErrUserNotFound
	}

	user.IsVerified = true
	updatedUser, err := s.userRepository.Update(ctx, s.db, user)
	if err != nil {
		return userDto.VerifyEmailResponse{}, err
	}

	_ = s.redis.Delete(ctx, key)

	return userDto.VerifyEmailResponse{
		Email:      updatedUser.Email,
		IsVerified: updatedUser.IsVerified,
	}, nil
}

func (s *authService) SendPasswordReset(ctx context.Context, req dto.SendPasswordResetRequest) error {
	user, err := s.userRepository.GetUserByEmail(ctx, s.db, req.Email)
	if err != nil {
		return userDto.ErrEmailNotFound
	}

	resetToken := s.jwtService.GenerateAccessToken(user.ID.String(), constants.TOKEN_ROLE_PASSWORD_RESET, user.TenantID.String())

	frontendURL := os.Getenv("FRONTEND_URL")
	resetLink := fmt.Sprintf("%s/reset-password?token=%s", frontendURL, resetToken)

	subject := "Ruta Segura — Restablecimiento de contraseña"
	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="es">
<body style="font-family:Arial,sans-serif;background:#f4f4f4;margin:0;padding:0;">
  <table width="100%%" cellpadding="0" cellspacing="0" style="padding:40px 0;">
    <tr>
      <td align="center">
        <table width="480" cellpadding="0" cellspacing="0" style="background:#ffffff;border-radius:8px;padding:40px;box-shadow:0 2px 8px rgba(0,0,0,0.08);">
          <tr>
            <td style="text-align:center;padding-bottom:24px;">
              <h2 style="color:#1a1a1a;margin:0;">Ruta Segura</h2>
            </td>
          </tr>
          <tr>
            <td style="color:#333333;font-size:15px;line-height:1.6;">
              <p>Hola <strong>%s</strong>,</p>
              <p>Recibimos una solicitud para restablecer tu contraseña. Haz clic en el botón para continuar:</p>
              <div style="text-align:center;margin:32px 0;">
                <a href="%s" style="background:#e53e3e;color:#ffffff;text-decoration:none;padding:14px 32px;border-radius:6px;font-size:16px;font-weight:bold;display:inline-block;">
                  Restablecer contraseña
                </a>
              </div>
              <p style="color:#888888;font-size:13px;">Si el botón no funciona, copia y pega este enlace en tu navegador:</p>
              <p style="word-break:break-all;font-size:12px;color:#aaaaaa;">%s</p>
              <p style="color:#888888;font-size:13px;">Este enlace expira en <strong>4 horas</strong>.<br>Si no solicitaste esto, ignora este mensaje.</p>
            </td>
          </tr>
          <tr>
            <td style="padding-top:32px;border-top:1px solid #eeeeee;text-align:center;color:#aaaaaa;font-size:12px;">
              Equipo Ruta Segura
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`, user.Name, resetLink, resetLink)

	return utils.SendMail(user.Email, subject, body)
}

func (s *authService) ResetPassword(ctx context.Context, req dto.ResetPasswordRequest) error {
	token, err := s.jwtService.ValidateToken(req.Token)
	if err != nil || !token.Valid {
		return dto.ErrPasswordResetToken
	}
	if role, roleErr := s.jwtService.GetRoleByToken(req.Token); roleErr != nil || role != constants.TOKEN_ROLE_PASSWORD_RESET {
		return dto.ErrPasswordResetToken
	}

	userId, err := s.jwtService.GetUserIDByToken(req.Token)
	if err != nil {
		return dto.ErrPasswordResetToken
	}

	// El enlace llega sin sesión: el tenant sale del token, no del request.
	if tokenTenantID, _ := s.jwtService.GetTenantIDByToken(req.Token); tokenTenantID != "" {
		if parsed, parseErr := uuid.Parse(tokenTenantID); parseErr == nil {
			ctx = tenant.WithTenant(ctx, parsed)
		}
	}

	user, err := s.userRepository.GetUserById(ctx, s.db, userId)
	if err != nil {
		return userDto.ErrUserNotFound
	}

	hashedPassword, err := helpers.HashPassword(req.NewPassword)
	if err != nil {
		return err
	}

	user.Password = hashedPassword
	_, err = s.userRepository.Update(ctx, s.db, user)
	if err != nil {
		return err
	}

	return nil
}
