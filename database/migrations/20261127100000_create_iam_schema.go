package migrations

import (
	"github.com/Caknoooo/go-gin-clean-starter/database"
	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"gorm.io/gorm"
)

func init() {
	database.RegisterMigration("20261127100000_create_iam_schema", Up20261127100000, Down20261127100000)
}

// Las claves foráneas hacia tenants y users no las declaran las entidades, así que se agregan por SQL.
var iamForeignKeys = []struct {
	table      string
	name       string
	column     string
	references string
	onDelete   string
}{
	{"iam.roles", "fk_iam_roles_tenant", "tenant_id", "tenants(id)", "CASCADE"},
	{"iam.roles", "fk_iam_roles_copied_from", "copied_from_role_id", "iam.roles(id)", "SET NULL"},
	{"iam.roles", "fk_iam_roles_created_by", "created_by_id", "users(id)", "SET NULL"},
	{"iam.tenant_clients", "fk_iam_tenant_clients_tenant", "tenant_id", "tenants(id)", "CASCADE"},
	{"iam.tenant_modules", "fk_iam_tenant_modules_tenant", "tenant_id", "tenants(id)", "CASCADE"},
	{"iam.tenant_interfaces", "fk_iam_tenant_interfaces_tenant", "tenant_id", "tenants(id)", "CASCADE"},
	{"iam.audit_log", "fk_iam_audit_log_tenant", "tenant_id", "tenants(id)", "SET NULL"},
	{"iam.audit_log", "fk_iam_audit_log_actor", "actor_user_id", "users(id)", "CASCADE"},
	{"users", "fk_users_iam_role", "role_id", "iam.roles(id)", "SET NULL"},
}

func Up20261127100000(db *gorm.DB) error {
	if err := db.Exec("CREATE SCHEMA IF NOT EXISTS iam").Error; err != nil {
		return err
	}

	if err := db.AutoMigrate(
		&entities.IamClient{},
		&entities.IamModule{},
		&entities.IamInterface{},
		&entities.IamPermission{},
		&entities.IamRole{},
		&entities.IamRolePermission{},
		&entities.IamTenantClient{},
		&entities.IamTenantModule{},
		&entities.IamTenantInterface{},
		&entities.IamAuditLog{},
	); err != nil {
		return err
	}

	if err := db.Exec("ALTER TABLE users ADD COLUMN IF NOT EXISTS role_id uuid").Error; err != nil {
		return err
	}
	if err := db.Exec("CREATE INDEX IF NOT EXISTS idx_users_role_id ON users (role_id)").Error; err != nil {
		return err
	}

	for _, fk := range iamForeignKeys {
		statement := "DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = '" + fk.name + "') THEN " +
			"ALTER TABLE " + fk.table + " ADD CONSTRAINT " + fk.name + " FOREIGN KEY (" + fk.column + ") REFERENCES " + fk.references + " ON DELETE " + fk.onDelete + "; " +
			"END IF; END $$"
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}

func Down20261127100000(db *gorm.DB) error {
	if err := db.Exec("ALTER TABLE users DROP CONSTRAINT IF EXISTS fk_users_iam_role").Error; err != nil {
		return err
	}
	if err := db.Exec("ALTER TABLE users DROP COLUMN IF EXISTS role_id").Error; err != nil {
		return err
	}
	return db.Exec("DROP SCHEMA IF EXISTS iam CASCADE").Error
}
