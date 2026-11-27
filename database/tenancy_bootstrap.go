package database

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/database/tenancy"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const defaultTenantName = "Ruta Segura"

// DefaultTenantSlug es el tenant al que pertenecen los datos previos a la
// multi-tenencia y el que se usa cuando un request no indica tenant.
func DefaultTenantSlug() string {
	if slug := strings.TrimSpace(os.Getenv("DEFAULT_TENANT_SLUG")); slug != "" {
		return slug
	}
	return "ruta-seg"
}

// tenantUniqueIndexes reemplazan a las restricciones únicas globales: dos
// tenants pueden repetir email, placa o código, uno solo no.
var tenantUniqueIndexes = []string{
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_users_tenant_email ON users (tenant_id, email)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_users_tenant_username ON users (tenant_id, username)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_users_tenant_google_id ON users (tenant_id, google_id)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_vehicles_tenant_placa ON vehicles (tenant_id, placa)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_vehicles_tenant_chassis ON vehicles (tenant_id, chassis)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_alarm_types_tenant_code ON alarm_types (COALESCE(tenant_id, '00000000-0000-0000-0000-000000000000'::uuid), code)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_fine_types_tenant_code ON micros.fine_types (COALESCE(tenant_id, '00000000-0000-0000-0000-000000000000'::uuid), code)`,
}

// globalUniqueColumns son las columnas que tenían unicidad global (como
// constraint o como índice, según la versión de GORM que creó la tabla).
var globalUniqueColumns = map[string][]string{
	"users":             {"email", "username", "google_id"},
	"vehicles":          {"placa", "chassis"},
	"alarm_types":       {"code"},
	"micros.fine_types": {"code"},
}

// prepareTenancy corre antes de AutoMigrate: crea tenants, siembra el tenant por
// defecto y agrega tenant_id con backfill a las tablas existentes, para que
// AutoMigrate encuentre la columna NOT NULL ya poblada en vez de fallar.
func prepareTenancy(db *gorm.DB) (uuid.UUID, error) {
	if err := db.AutoMigrate(&entities.Tenant{}); err != nil {
		return uuid.Nil, fmt.Errorf("creando tabla tenants: %w", err)
	}

	defaultID, err := ensureDefaultTenant(db)
	if err != nil {
		return uuid.Nil, err
	}

	for table, mode := range tenancy.Tables {
		if !db.Migrator().HasTable(table) {
			continue
		}
		statements := []string{fmt.Sprintf(`ALTER TABLE %s ADD COLUMN IF NOT EXISTS tenant_id uuid`, table)}
		if mode == tenancy.Strict {
			statements = append(statements,
				fmt.Sprintf(`UPDATE %s SET tenant_id = '%s' WHERE tenant_id IS NULL`, table, defaultID),
				fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN tenant_id SET NOT NULL`, table),
			)
		}
		for _, sql := range statements {
			if err := db.Exec(sql).Error; err != nil {
				return uuid.Nil, fmt.Errorf("agregando tenant_id a %s: %w", table, err)
			}
		}
	}

	for table, columns := range globalUniqueColumns {
		if !db.Migrator().HasTable(table) {
			continue
		}
		for _, columnName := range columns {
			if err := dropSingleColumnUniques(db, table, columnName); err != nil {
				return uuid.Nil, err
			}
		}
	}

	return defaultID, nil
}

// finishTenancy corre después de AutoMigrate, cuando todas las tablas existen.
func finishTenancy(db *gorm.DB) error {
	for table := range tenancy.Tables {
		constraintName := "fk_" + strings.ReplaceAll(table, ".", "_") + "_tenant"
		var exists bool
		if err := db.Raw(`SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = ?)`, constraintName).Scan(&exists).Error; err != nil {
			return err
		}
		if exists {
			continue
		}
		sql := fmt.Sprintf(`ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (tenant_id) REFERENCES tenants(id)`, table, constraintName)
		if err := db.Exec(sql).Error; err != nil {
			return fmt.Errorf("agregando FK de tenant a %s: %w", table, err)
		}
	}

	if err := db.Exec(`ALTER TABLE vehicles ALTER COLUMN placa DROP NOT NULL`).Error; err != nil {
		return fmt.Errorf("placa nullable: %w", err)
	}

	for _, sql := range tenantUniqueIndexes {
		if err := db.Exec(sql).Error; err != nil {
			return fmt.Errorf("creando índice único por tenant: %w", err)
		}
	}
	return nil
}

func ensureDefaultTenant(db *gorm.DB) (uuid.UUID, error) {
	slug := DefaultTenantSlug()
	var existing entities.Tenant
	err := db.Where("slug = ?", slug).Take(&existing).Error
	if err == nil {
		enableGoogle := `UPDATE tenants SET settings = settings || jsonb_build_object('auth', COALESCE(settings->'auth', '{}'::jsonb) || '{"google_login": true}'::jsonb) WHERE id = ? AND settings->'auth'->'google_login' IS NULL`
		if err := db.Exec(enableGoogle, existing.ID).Error; err != nil {
			return uuid.Nil, fmt.Errorf("habilitando Google en %s: %w", slug, err)
		}
		return existing.ID, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return uuid.Nil, err
	}

	googleLogin := true
	created := entities.Tenant{Slug: slug, Name: defaultTenantName}
	created.Settings.Auth.GoogleLogin = &googleLogin
	if err := db.Create(&created).Error; err != nil {
		return uuid.Nil, fmt.Errorf("sembrando tenant %s: %w", slug, err)
	}
	return created.ID, nil
}

// dropSingleColumnUniques borra constraints e índices únicos de una sola columna,
// sin depender de su nombre (GORM los nombró distinto según la versión).
func dropSingleColumnUniques(db *gorm.DB, table, columnName string) error {
	schemaName, tableName := "public", table
	if parts := strings.SplitN(table, ".", 2); len(parts) == 2 {
		schemaName, tableName = parts[0], parts[1]
	}

	var constraints []string
	err := db.Raw(`
		SELECT c.conname
		FROM pg_constraint c
		JOIN pg_class t ON t.oid = c.conrelid
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = c.conkey[1]
		WHERE c.contype = 'u' AND n.nspname = ? AND t.relname = ?
		  AND array_length(c.conkey, 1) = 1 AND a.attname = ?`,
		schemaName, tableName, columnName).Scan(&constraints).Error
	if err != nil {
		return err
	}
	for _, name := range constraints {
		if err := db.Exec(fmt.Sprintf(`ALTER TABLE %s DROP CONSTRAINT IF EXISTS "%s"`, table, name)).Error; err != nil {
			return err
		}
	}

	var indexes []string
	err = db.Raw(`
		SELECT i.relname
		FROM pg_index x
		JOIN pg_class i ON i.oid = x.indexrelid
		JOIN pg_class t ON t.oid = x.indrelid
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = x.indkey[0]
		WHERE x.indisunique AND NOT x.indisprimary AND n.nspname = ? AND t.relname = ?
		  AND x.indnatts = 1 AND x.indexprs IS NULL AND a.attname = ?`,
		schemaName, tableName, columnName).Scan(&indexes).Error
	if err != nil {
		return err
	}
	for _, name := range indexes {
		if err := db.Exec(fmt.Sprintf(`DROP INDEX IF EXISTS "%s"."%s"`, schemaName, name)).Error; err != nil {
			return err
		}
	}
	return nil
}
