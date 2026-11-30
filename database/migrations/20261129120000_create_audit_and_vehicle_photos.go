package migrations

import (
	"github.com/Caknoooo/go-gin-clean-starter/database"
	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"gorm.io/gorm"
)

func init() {
	database.RegisterMigration("20261129120000_create_audit_and_vehicle_photos", Up20261129120000CreateAuditAndVehiclePhotos, Down20261129120000CreateAuditAndVehiclePhotos)
}

func Up20261129120000CreateAuditAndVehiclePhotos(db *gorm.DB) error {
	if err := db.AutoMigrate(&entities.AuditLog{}, &entities.VehiclePhoto{}); err != nil {
		return err
	}
	for _, column := range []string{"CreatedByID", "UpdatedByID"} {
		if !db.Migrator().HasColumn(&entities.Vehicle{}, column) {
			if err := db.Migrator().AddColumn(&entities.Vehicle{}, column); err != nil {
				return err
			}
		}
	}
	return nil
}

func Down20261129120000CreateAuditAndVehiclePhotos(db *gorm.DB) error {
	for _, column := range []string{"CreatedByID", "UpdatedByID"} {
		if db.Migrator().HasColumn(&entities.Vehicle{}, column) {
			if err := db.Migrator().DropColumn(&entities.Vehicle{}, column); err != nil {
				return err
			}
		}
	}
	if err := db.Migrator().DropTable(&entities.VehiclePhoto{}); err != nil {
		return err
	}
	return db.Migrator().DropTable(&entities.AuditLog{})
}
