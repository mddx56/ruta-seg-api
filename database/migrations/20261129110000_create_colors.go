package migrations

import (
	"github.com/Caknoooo/go-gin-clean-starter/database"
	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var initialColors = []struct{ name, hex string }{
	{"Blanco", "#FFFFFF"},
	{"Negro", "#111111"},
	{"Gris", "#808080"},
	{"Plateado", "#C0C0C0"},
	{"Rojo", "#D32F2F"},
	{"Azul", "#1976D2"},
	{"Verde", "#388E3C"},
	{"Amarillo", "#FBC02D"},
	{"Naranja", "#F57C00"},
	{"Marrón", "#6D4C41"},
}

func init() {
	database.RegisterMigration("20261129110000_create_colors", Up20261129110000CreateColors, Down20261129110000CreateColors)
}

func Up20261129110000CreateColors(db *gorm.DB) error {
	if err := db.AutoMigrate(&entities.Color{}, &entities.ModelColor{}); err != nil {
		return err
	}
	for _, color := range initialColors {
		hex := color.hex
		record := entities.Color{Name: color.name, Hex: &hex}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&record).Error; err != nil {
			return err
		}
	}
	return nil
}

func Down20261129110000CreateColors(db *gorm.DB) error {
	if err := db.Migrator().DropTable(&entities.ModelColor{}); err != nil {
		return err
	}
	return db.Migrator().DropTable(&entities.Color{})
}
