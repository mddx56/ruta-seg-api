package authz

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/epochcache"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	epochKey        = "iam:v1:epoch"
	effectiveKeyFmt = "iam:v1:effective:%s:%s:%s"
	accessKeyFmt    = "iam:v1:me:%s:%s:%s"
	cacheTTL        = 5 * time.Minute
	iamTablePrefix  = "iam."
	iamAuditTable   = "iam.audit_log"
	usersTable      = "users"
	callbackName    = "authz:invalidate"
)

// Columnas de users que cambian lo que un usuario puede hacer.
var userAccessColumns = []string{`"role_id"`, `"is_blocked"`, `"status"`, `"tenant_id"`}

type cachedEffective struct {
	Active     bool              `json:"active"`
	All        bool              `json:"all"`
	Grants     map[string]string `json:"grants"`
	Standalone []string          `json:"standalone,omitempty"`
}

// Effective responde desde Redis (época y entrada en un solo pipeline). Si la clave falta o su época quedó vieja,
// recalcula desde Postgres con singleflight y la guarda. Si Redis falla, decide con Postgres.
func (a *Authorizer) Effective(ctx context.Context, userID, tenantID uuid.UUID, client Client) (Effective, error) {
	key := fmt.Sprintf(effectiveKeyFmt, tenantID, userID, client)

	var cached cachedEffective
	hit, epoch, redisErr := a.cache.Get(ctx, key, &cached)
	if redisErr == nil && hit {
		grants := make(map[Permission]string, len(cached.Grants))
		for code, scope := range cached.Grants {
			grants[Permission(code)] = scope
		}
		standalone := make(map[Permission]bool, len(cached.Standalone))
		for _, code := range cached.Standalone {
			standalone[Permission(code)] = true
		}
		return Effective{Active: cached.Active, All: cached.All, Grants: grants, Standalone: standalone}, nil
	}

	value, err, _ := a.group.Do(key, func() (any, error) {
		return a.compute(ctx, userID, tenantID, client)
	})
	if err != nil {
		return Effective{}, err
	}
	effective := value.(Effective)
	if redisErr == nil {
		grants := make(map[string]string, len(effective.Grants))
		for code, scope := range effective.Grants {
			grants[string(code)] = scope
		}
		standalone := make([]string, 0, len(effective.Standalone))
		for code := range effective.Standalone {
			standalone = append(standalone, string(code))
		}
		a.cache.Set(ctx, key, epoch, cachedEffective{Active: effective.Active, All: effective.All, Grants: grants, Standalone: standalone}, cacheTTL)
	}
	return effective, nil
}

// Invalidate sube la época: toda entrada guardada antes deja de valer y se recalcula en el siguiente request.
func (a *Authorizer) Invalidate(ctx context.Context) {
	a.cache.Bump(ctx)
}

// RegisterInvalidation invalida la caché cuando cambia algo que afecta permisos: cualquier tabla del schema iam
// y las columnas de users que cambian el acceso (rol, bloqueo, estado, tenant).
func (a *Authorizer) RegisterInvalidation(db *gorm.DB) error {
	return a.cache.RegisterWrites(db, callbackName, touchesAccess)
}

func touchesAccess(table, sql string) bool {
	switch {
	case table == iamAuditTable:
		return false
	case strings.HasPrefix(table, iamTablePrefix):
		return true
	case table == usersTable:
		return userAccessChanged(sql)
	case table == "":
		lower := strings.ToLower(sql)
		return strings.Contains(lower, iamTablePrefix) && !strings.Contains(lower, iamAuditTable)
	}
	return false
}

func userAccessChanged(sql string) bool {
	head := strings.ToUpper(strings.TrimSpace(sql))
	if !strings.HasPrefix(head, "UPDATE") {
		return strings.HasPrefix(head, "DELETE")
	}
	clause := epochcache.SetClause(sql)
	for _, column := range userAccessColumns {
		if strings.Contains(clause, column) {
			return true
		}
	}
	return false
}
