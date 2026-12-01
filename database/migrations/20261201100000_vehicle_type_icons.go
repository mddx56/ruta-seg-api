package migrations

import (
	"github.com/Caknoooo/go-gin-clean-starter/database"
	"gorm.io/gorm"
)

const vehicleTypeColorCheck = "chk_vehicle_types_color"

func init() {
	database.RegisterMigration("20261201100000_vehicle_type_icons", Up20261201100000VehicleTypeIcons, Down20261201100000VehicleTypeIcons)
}

func Up20261201100000VehicleTypeIcons(db *gorm.DB) error {
	statements := []string{
		`ALTER TABLE vehicle_types ADD COLUMN IF NOT EXISTS icon_web varchar(64)`,
		`ALTER TABLE vehicle_types ADD COLUMN IF NOT EXISTS icon_mobile varchar(64)`,
		`ALTER TABLE vehicle_types ADD COLUMN IF NOT EXISTS color varchar(7) NOT NULL DEFAULT '#6B7280'`,
		`ALTER TABLE vehicle_types DROP CONSTRAINT IF EXISTS ` + vehicleTypeColorCheck,
		`ALTER TABLE vehicle_types ADD CONSTRAINT ` + vehicleTypeColorCheck + ` CHECK (color ~ '^#[0-9A-Fa-f]{6}$')`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}

func Down20261201100000VehicleTypeIcons(db *gorm.DB) error {
	statements := []string{
		`ALTER TABLE vehicle_types DROP CONSTRAINT IF EXISTS ` + vehicleTypeColorCheck,
		`ALTER TABLE vehicle_types DROP COLUMN IF EXISTS color`,
		`ALTER TABLE vehicle_types DROP COLUMN IF EXISTS icon_mobile`,
		`ALTER TABLE vehicle_types DROP COLUMN IF EXISTS icon_web`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}
