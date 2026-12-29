package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	appRepo "github.com/Caknoooo/go-gin-clean-starter/modules/app_version/repository"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/controller"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/dto"
	authRepo "github.com/Caknoooo/go-gin-clean-starter/modules/auth/repository"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	tenantService "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	userDto "github.com/Caknoooo/go-gin-clean-starter/modules/user/dto"
	userRepo "github.com/Caknoooo/go-gin-clean-starter/modules/user/repository"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/helpers"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do"
	"gorm.io/gorm"
)

const testPassword = "secreto123"

var (
	defaultTenantID = uuid.New()
	vianTenantID    = uuid.New()
	emptyTenantID   = uuid.New()

	tenantSlugs = map[uuid.UUID]string{defaultTenantID: "ruta-seg", vianTenantID: "vian", emptyTenantID: "sin-version"}
)

type fakeTokens struct {
	authRepo.RefreshTokenRepository
	stored map[string]entities.RefreshToken
}

func (f *fakeTokens) Create(_ context.Context, _ *gorm.DB, token entities.RefreshToken) (entities.RefreshToken, error) {
	return token, nil
}

func (f *fakeTokens) FindByToken(_ context.Context, _ *gorm.DB, token string) (entities.RefreshToken, error) {
	found, ok := f.stored[token]
	if !ok {
		return entities.RefreshToken{}, gorm.ErrRecordNotFound
	}
	return found, nil
}

func (f *fakeTokens) DeleteByToken(context.Context, *gorm.DB, string) error { return nil }

type fakeUsers struct {
	userRepo.UserRepository
	user entities.User
}

func (f fakeUsers) GetUserByUsernameOrEmail(context.Context, *gorm.DB, string) (entities.User, error) {
	return f.user, nil
}

// fakeVersions responde según el tenant del contexto, como el plugin de tenancy.
type fakeVersions struct {
	appRepo.AppVersionRepository
}

func (fakeVersions) GetLatestVersion(ctx context.Context, _ *gorm.DB) (entities.AppVersion, error) {
	id, ok := tenant.FromContext(ctx)
	if !ok {
		return entities.AppVersion{VersionName: "de cualquier empresa"}, nil
	}
	if id == emptyTenantID {
		return entities.AppVersion{}, gorm.ErrRecordNotFound
	}
	return entities.AppVersion{VersionName: tenantSlugs[id]}, nil
}

type fakeTenants struct {
	tenantService.TenantService
}

func (fakeTenants) ByID(_ context.Context, id uuid.UUID) (entities.Tenant, error) {
	return entities.Tenant{ID: id, Slug: tenantSlugs[id]}, nil
}

// Settings habilita Google solo en el tenant por defecto, igual que la migración.
func (fakeTenants) Settings(ctx context.Context) (entities.TenantSettings, error) {
	id, _ := tenant.FromContext(ctx)
	enabled := id == defaultTenantID
	return entities.TenantSettings{Auth: entities.AuthRules{GoogleLogin: &enabled}}, nil
}

type fakeRedis struct {
	redisProvider.RedisService
	values map[string]string
	client *redis.Client
}

func newFakeRedis() *fakeRedis {
	// Cliente sin servidor: solo recibe el índice por usuario, cuyos errores se ignoran.
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1, DialTimeout: 10 * time.Millisecond})
	return &fakeRedis{values: map[string]string{}, client: client}
}

func (f *fakeRedis) Get(_ context.Context, key string) (string, error) {
	value, ok := f.values[key]
	if !ok {
		return "", redis.Nil
	}
	return value, nil
}

func (f *fakeRedis) Set(_ context.Context, key string, value interface{}, _ time.Duration) error {
	f.values[key], _ = value.(string)
	return nil
}

func (f *fakeRedis) Delete(_ context.Context, key string) error {
	delete(f.values, key)
	return nil
}

func (f *fakeRedis) GetInt(context.Context, string) (int64, bool, error) { return 0, false, nil }

func (f *fakeRedis) Client() *redis.Client { return f.client }

func activeUser(t *testing.T, tenantID uuid.UUID) entities.User {
	t.Helper()
	hashed, err := helpers.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	user := entities.User{ID: uuid.New(), TenantID: tenantID, Password: hashed}
	user.Status = true
	return user
}

func sessionToken(token string, user entities.User) entities.RefreshToken {
	return entities.RefreshToken{ID: uuid.New(), UserID: user.ID, Token: token, ExpiresAt: time.Now().Add(time.Hour), User: user}
}

func newAuthService(t *testing.T, users userRepo.UserRepository, tokens authRepo.RefreshTokenRepository, cache redisProvider.RedisService) service.AuthService {
	t.Helper()
	t.Setenv("JWT_SECRET", "test")
	return service.NewAuthService(users, tokens, fakeVersions{}, fakeTenants{}, service.NewJWTService(), cache, nil)
}

func TestSessionCarriesUserTenant(t *testing.T) {
	// El request llega identificado como el tenant por defecto (refresh sin X-Tenant).
	requestCtx := tenant.WithTenant(context.Background(), defaultTenantID)

	login := func(t *testing.T, user entities.User) (dto.TokenResponse, error) {
		email := "usuario@test.com"
		auth := newAuthService(t, fakeUsers{user: user}, &fakeTokens{}, nil)
		return auth.Login(requestCtx, userDto.UserLoginRequest{Email: &email, Password: testPassword})
	}
	refresh := func(t *testing.T, user entities.User) (dto.TokenResponse, error) {
		tokens := &fakeTokens{stored: map[string]entities.RefreshToken{"current": sessionToken("current", user)}}
		return newAuthService(t, nil, tokens, nil).RefreshToken(requestCtx, dto.RefreshTokenRequest{RefreshToken: "current"})
	}
	refreshWithinGrace := func(t *testing.T, user entities.User) (dto.TokenResponse, error) {
		tokens := &fakeTokens{stored: map[string]entities.RefreshToken{"successor": sessionToken("successor", user)}}
		cache := newFakeRedis()
		cache.values["auth:rt:grace:rotated"] = "successor"
		return newAuthService(t, nil, tokens, cache).RefreshToken(requestCtx, dto.RefreshTokenRequest{RefreshToken: "rotated"})
	}

	tests := []struct {
		name       string
		flow       func(*testing.T, entities.User) (dto.TokenResponse, error)
		tenantID   uuid.UUID
		wantSlug   string
		wantAppFor string
	}{
		{name: "login vian", flow: login, tenantID: vianTenantID, wantSlug: "vian", wantAppFor: "vian"},
		{name: "login ruta-seg", flow: login, tenantID: defaultTenantID, wantSlug: "ruta-seg", wantAppFor: "ruta-seg"},
		{name: "login sin versión registrada", flow: login, tenantID: emptyTenantID, wantSlug: "sin-version"},
		{name: "refresh vian sin X-Tenant", flow: refresh, tenantID: vianTenantID, wantSlug: "vian", wantAppFor: "vian"},
		{name: "refresh sin versión registrada", flow: refresh, tenantID: emptyTenantID, wantSlug: "sin-version"},
		{name: "refresh en ventana de gracia", flow: refreshWithinGrace, tenantID: vianTenantID, wantSlug: "vian", wantAppFor: "vian"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response, err := test.flow(t, activeUser(t, test.tenantID))
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}

			if response.Tenant == nil || response.Tenant.Slug != test.wantSlug {
				t.Errorf("tenant = %+v, se esperaba %q", response.Tenant, test.wantSlug)
			}
			switch {
			case test.wantAppFor == "" && response.App != nil:
				t.Errorf("app = %q, se esperaba vacío", response.App.VersionName)
			case test.wantAppFor != "" && (response.App == nil || response.App.VersionName != test.wantAppFor):
				t.Errorf("app = %+v, se esperaba la de %q", response.App, test.wantAppFor)
			}
		})
	}
}

func TestCachedRefreshTokenKeepsTenant(t *testing.T) {
	user := activeUser(t, vianTenantID)

	tests := []struct {
		name string
		// stale reemplaza la entrada en caché por una sin tenant_id (formato anterior).
		stale string
	}{
		{name: "entrada nueva conserva el tenant"},
		{name: "entrada antigua sin tenant se relee de la base", stale: `{"id":"` + uuid.NewString() + `","user_id":"` + user.ID.String() +
			`","expires_at":"2999-01-01T00:00:00Z","user":{"id":"` + user.ID.String() + `","status":true}}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tokens := &fakeTokens{stored: map[string]entities.RefreshToken{"current": sessionToken("current", user)}}
			cache := newFakeRedis()
			repository := authRepo.NewRefreshTokenCacheRepository(tokens, cache)
			if _, err := repository.FindByToken(context.Background(), nil, "current"); err != nil {
				t.Fatal(err)
			}
			if test.stale == "" {
				delete(tokens.stored, "current")
			} else {
				cache.values["auth:rt:current"] = test.stale
			}

			found, err := repository.FindByToken(context.Background(), nil, "current")
			if err != nil {
				t.Fatal(err)
			}
			if found.User.TenantID != vianTenantID {
				t.Errorf("tenant = %s, se esperaba %s", found.User.TenantID, vianTenantID)
			}
		})
	}
}

func TestGoogleLoginOnlyForEnabledTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	injector := do.New()
	do.ProvideNamedValue(injector, constants.DB, (*gorm.DB)(nil))
	do.ProvideValue[tenantService.TenantService](injector, fakeTenants{})
	auth := controller.NewAuthController(injector, newAuthService(t, nil, nil, nil))

	tests := []struct {
		name         string
		handler      gin.HandlerFunc
		tenantID     uuid.UUID
		cookieTenant uuid.UUID
		wantStatus   int
	}{
		{name: "ruta-seg inicia con Google", handler: auth.GoogleRedirect, tenantID: defaultTenantID, wantStatus: http.StatusTemporaryRedirect},
		{name: "vian no puede iniciar", handler: auth.GoogleRedirect, tenantID: vianTenantID, wantStatus: http.StatusForbidden},
		{name: "vian no puede volver con la cookie cambiada", handler: auth.GoogleCallback, tenantID: defaultTenantID, cookieTenant: vianTenantID, wantStatus: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			request := httptest.NewRequest(http.MethodGet, "/api/auth/google?state=abc&code=xyz", nil)
			ctx.Request = request.WithContext(tenant.WithTenant(request.Context(), test.tenantID))
			if test.cookieTenant != uuid.Nil {
				ctx.Request.AddCookie(&http.Cookie{Name: "oauth_state", Value: "abc"})
				ctx.Request.AddCookie(&http.Cookie{Name: "oauth_tenant", Value: test.cookieTenant.String()})
			}

			test.handler(ctx)
			ctx.Writer.WriteHeaderNow()

			if recorder.Code != test.wantStatus {
				t.Errorf("estado = %d, se esperaba %d", recorder.Code, test.wantStatus)
			}
		})
	}
}
