package migrations

import (
	"github.com/Caknoooo/go-gin-clean-starter/database"
	"gorm.io/gorm"
)

func init() {
	database.RegisterMigration("20261201130000_refresh_tokens_client", Up20261201130000RefreshTokensClient, Down20261201130000RefreshTokensClient)
}

func Up20261201130000RefreshTokensClient(db *gorm.DB) error {
	return db.Exec(`ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS client varchar(20) NOT NULL DEFAULT 'web'`).Error
}

func Down20261201130000RefreshTokensClient(db *gorm.DB) error {
	return db.Exec(`ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS client`).Error
}
