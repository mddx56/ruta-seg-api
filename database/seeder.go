package database

import (
	"context"
	"fmt"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/database/seeders/seeds"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"gorm.io/gorm"
)

func Seeder(db *gorm.DB) error {
	platformDB := db.WithContext(tenant.WithPlatformScope(context.Background()))

	var defaultTenant entities.Tenant
	if err := platformDB.Where("slug = ?", DefaultTenantSlug()).Take(&defaultTenant).Error; err != nil {
		return fmt.Errorf("no existe el tenant por defecto %q (correr --migrate:run antes): %w", DefaultTenantSlug(), err)
	}
	// Usuarios y rutas sembrados son datos de negocio del tenant por defecto.
	tenantDB := db.WithContext(tenant.WithTenant(context.Background(), defaultTenant.ID))

	if err := seeds.ListUserSeeder(tenantDB); err != nil {
		return err
	}

	if err := seeds.RouteSeeder(tenantDB); err != nil {
		return err
	}

	// Los tipos de multa sembrados son catálogo del sistema (tenant_id NULL).
	if err := seeds.FineTypeSeeder(platformDB); err != nil {
		return err
	}

	if err := seeds.NotificationTypeSeeder(platformDB); err != nil {
		return err
	}

	return nil
}
