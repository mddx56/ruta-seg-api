package middlewares_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/middlewares"
	"github.com/Caknoooo/go-gin-clean-starter/modules/auth/service"
	tenantService "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"
)

var (
	rutaSeg = entities.Tenant{ID: uuid.New(), Slug: "ruta-seg"}
	vian    = entities.Tenant{ID: uuid.New(), Slug: "vian"}
)

type fakeTenants struct {
	tenantService.TenantService
}

func (fakeTenants) Resolve(_ context.Context, slug, _, _ string) (entities.Tenant, bool, error) {
	found, explicit := rutaSeg, false
	switch slug {
	case vian.Slug:
		found, explicit = vian, true
	case rutaSeg.Slug:
		explicit = true
	}
	found.Status = true
	return found, explicit, nil
}

func (fakeTenants) Default(context.Context) (entities.Tenant, error) { return rutaSeg, nil }

func TestPublicRouteTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", "test")
	jwtService := service.NewJWTService()

	tokenFor := func(role string) string {
		return jwtService.GenerateAccessToken(uuid.NewString(), role, vian.ID.String())
	}
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"tenant_id": vian.ID.String(),
		"exp":       time.Now().Add(-time.Hour).Unix(),
	}).SignedString([]byte("test"))
	if err != nil {
		t.Fatal(err)
	}

	var got uuid.UUID
	router := gin.New()
	router.Use(middlewares.ResolveTenant(fakeTenants{}))
	router.GET("/api/app-version/latest", middlewares.TenantFromToken(jwtService), func(ctx *gin.Context) {
		got, _ = tenant.FromContext(ctx.Request.Context())
	})

	tests := []struct {
		name       string
		token      string
		header     string
		wantStatus int
		wantTenant uuid.UUID
	}{
		{name: "el token manda sin X-Tenant", token: tokenFor(constants.ENUM_ROLE_USER), wantStatus: http.StatusOK, wantTenant: vian.ID},
		{name: "sin token usa X-Tenant", header: "vian", wantStatus: http.StatusOK, wantTenant: vian.ID},
		{name: "sin token ni X-Tenant usa el de defecto", wantStatus: http.StatusOK, wantTenant: rutaSeg.ID},
		{name: "token de otra empresa que X-Tenant se rechaza", token: tokenFor(constants.ENUM_ROLE_USER), header: "ruta-seg", wantStatus: http.StatusForbidden},
		{name: "super admin elige empresa", token: tokenFor(constants.ENUM_ROLE_SUPER_ADMIN), header: "ruta-seg", wantStatus: http.StatusOK, wantTenant: rutaSeg.ID},
		{name: "token vencido no bloquea", token: expired, header: "vian", wantStatus: http.StatusOK, wantTenant: vian.ID},
		{name: "token de reset se ignora", token: tokenFor(constants.TOKEN_ROLE_PASSWORD_RESET), wantStatus: http.StatusOK, wantTenant: rutaSeg.ID},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got = uuid.Nil
			request := httptest.NewRequest(http.MethodGet, "/api/app-version/latest", nil)
			if test.token != "" {
				request.Header.Set("Authorization", "Bearer "+test.token)
			}
			if test.header != "" {
				request.Header.Set(middlewares.HeaderTenant, test.header)
			}
			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus || got != test.wantTenant {
				t.Errorf("estado = %d tenant = %s, se esperaba %d %s", recorder.Code, got, test.wantStatus, test.wantTenant)
			}
		})
	}
}
