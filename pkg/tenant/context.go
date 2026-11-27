// Package tenant transporta el tenant activo dentro del context.Context.
//
// El plugin de GORM (database/tenancy) lee este contexto para filtrar cada
// consulta por tenant_id, así que todo acceso a datos de negocio necesita un
// tenant explícito o un scope de plataforma declarado a propósito.
package tenant

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

type contextKey struct{}

type scope struct {
	id       uuid.UUID
	platform bool
}

// ErrMissingTenant se devuelve cuando una operación sobre datos de negocio no
// tiene tenant en el contexto (fail-closed: nunca se devuelven datos de todos).
var ErrMissingTenant = errors.New("operación sin tenant en el contexto")

// WithTenant fija el tenant activo.
func WithTenant(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, contextKey{}, scope{id: id})
}

// WithPlatformScope desactiva el filtro por tenant. Solo para procesos de
// plataforma (gRPC del socket, jobs, seeders, super_admin gestionando tenants):
// cada uso debe ser evidente en code review.
func WithPlatformScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, contextKey{}, scope{platform: true})
}

// FromContext devuelve el tenant activo; ok es false si no hay tenant o si el
// contexto es de plataforma.
func FromContext(ctx context.Context) (uuid.UUID, bool) {
	if ctx == nil {
		return uuid.Nil, false
	}
	s, ok := ctx.Value(contextKey{}).(scope)
	if !ok || s.platform || s.id == uuid.Nil {
		return uuid.Nil, false
	}
	return s.id, true
}

// IsPlatform indica si el contexto opera sin filtro de tenant.
func IsPlatform(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	s, ok := ctx.Value(contextKey{}).(scope)
	return ok && s.platform
}

// Detach copia el scope de tenant de src a un contexto nuevo sin cancelación,
// para goroutines que sobreviven al request que las lanzó.
func Detach(src context.Context) context.Context {
	ctx := context.Background()
	if s, ok := src.Value(contextKey{}).(scope); ok {
		return context.WithValue(ctx, contextKey{}, s)
	}
	return ctx
}

// SQLFilter arma el filtro para consultas Raw, que el plugin de GORM no puede
// reescribir. Devuelve "" en scope de plataforma y error si no hay tenant.
//
//	filter, args, err := tenant.SQLFilter(ctx, "v.tenant_id")
//	sql := "SELECT ... WHERE v.status = true" + filter
func SQLFilter(ctx context.Context, column string) (string, []any, error) {
	if IsPlatform(ctx) {
		return "", nil, nil
	}
	id, ok := FromContext(ctx)
	if !ok {
		return "", nil, ErrMissingTenant
	}
	return " AND " + column + " = ?", []any{id}, nil
}
