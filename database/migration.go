package database

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) error {
	// El migrator de GORM consulta las tablas con Table(x).Rows(), que pasa por el
	// plugin de tenancy: sin scope de plataforma fallaría por falta de tenant.
	db = db.WithContext(tenant.WithPlatformScope(context.Background()))

	if err := db.Exec("CREATE SCHEMA IF NOT EXISTS micros").Error; err != nil {
		return err
	}

	if _, err := prepareTenancy(db); err != nil {
		return err
	}

	if err := db.AutoMigrate(
		&entities.Tenant{},
		&entities.Migration{},
		&entities.User{},
		&entities.RefreshToken{},
		&entities.Position{},
		&entities.AlarmType{},
		&entities.AlarmRule{},
		&entities.AlarmIncident{},
		&entities.NotificationEvent{},
		&entities.Geofence{},
		&entities.Make{},
		&entities.VehicleType{},
		&entities.VehicleSubtype{},
		&entities.VehiclePhoto{},
		&entities.AuditLog{},
		&entities.Color{},
		&entities.ModelColor{},
		&entities.Model{},
		&entities.Vehicle{},
		&entities.Device{},
		&entities.DeviceInstallation{},
		&entities.GroupDevice{},
		&entities.LogSocket{},
		&entities.AppVersion{},
		&entities.DeviceLastPosition{}, // Caché de última posición por device
		&entities.Route{},
		&entities.RouteStop{},
		&entities.VehicleRoute{},
		&entities.Lap{},
		&entities.RouteFare{},
		&entities.LapCharge{},
		&entities.FineType{},
		&entities.Fine{},
		&entities.UserDeviceToken{},
		&entities.Notification{},
		&entities.NotificationType{},
		&entities.UserNotification{},
		&entities.NotificationPreference{},
	); err != nil {
		return err
	}

	if err := finishTenancy(db); err != nil {
		return err
	}

	manager := NewMigrationManager(db)
	return manager.Run()
}
