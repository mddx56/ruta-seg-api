package migrations

import (
	"github.com/Caknoooo/go-gin-clean-starter/database"
	"gorm.io/gorm"
)

func init() {
	database.RegisterMigration("20261201120000_users_login_lookup_indexes", Up20261201120000UsersLoginLookupIndexes, Down20261201120000UsersLoginLookupIndexes)
}

func Up20261201120000UsersLoginLookupIndexes(db *gorm.DB) error {
	statements := []string{
		`CREATE INDEX IF NOT EXISTS idx_users_tenant_lower_email ON users (tenant_id, lower(email))`,
		`CREATE INDEX IF NOT EXISTS idx_users_tenant_lower_username ON users (tenant_id, lower(username))`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}

func Down20261201120000UsersLoginLookupIndexes(db *gorm.DB) error {
	statements := []string{
		`DROP INDEX IF EXISTS idx_users_tenant_lower_username`,
		`DROP INDEX IF EXISTS idx_users_tenant_lower_email`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}
