package migrations

import (
	"github.com/Caknoooo/go-gin-clean-starter/database"
	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"gorm.io/gorm"
)

func init() {
	database.RegisterMigration("20261129100000_add_subtype_and_engine_cc_to_models", Up20261129100000AddSubtypeAndEngineCCToModels, Down20261129100000AddSubtypeAndEngineCCToModels)
}

func Up20261129100000AddSubtypeAndEngineCCToModels(db *gorm.DB) error {
	if err := db.AutoMigrate(&entities.VehicleSubtype{}); err != nil {
		return err
	}
	for _, column := range []string{"SubtypeID", "EngineCC"} {
		if !db.Migrator().HasColumn(&entities.Model{}, column) {
			if err := db.Migrator().AddColumn(&entities.Model{}, column); err != nil {
				return err
			}
		}
	}
	return nil
}

func Down20261129100000AddSubtypeAndEngineCCToModels(db *gorm.DB) error {
	for _, column := range []string{"SubtypeID", "EngineCC"} {
		if db.Migrator().HasColumn(&entities.Model{}, column) {
			if err := db.Migrator().DropColumn(&entities.Model{}, column); err != nil {
				return err
			}
		}
	}
	return db.Migrator().DropTable(&entities.VehicleSubtype{})
}
