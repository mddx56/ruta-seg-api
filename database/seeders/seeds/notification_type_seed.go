package seeds

import (
	"fmt"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"gorm.io/gorm"
)

// NotificationTypeSeeder carga el catálogo global de alarmas. Es idempotente: solo inserta los
// códigos que faltan, para no pisar lo que haya editado un super_admin.
func NotificationTypeSeeder(db *gorm.DB) error {
	notificationTypes := []entities.NotificationType{
		{Code: entities.NotificationPowerDisconnected, Name: "Batería desconectada", Level: entities.NotificationLevelCritical, DefaultEnabled: true},
		{Code: entities.NotificationIgnitionOn, Name: "Movilidad encendida", Level: entities.NotificationLevelInfo, DefaultEnabled: false},
		{Code: entities.NotificationLowInternalBattery, Name: "Batería interna menor al 20 %", Level: entities.NotificationLevelWarning, DefaultEnabled: true},
		{Code: entities.NotificationMovingWhileOff, Name: "Vehículo en movimiento y apagado", Level: entities.NotificationLevelCritical, DefaultEnabled: true},
		{Code: entities.NotificationSpeedExceeded, Name: "Exceso de velocidad", Level: entities.NotificationLevelWarning, DefaultEnabled: true, RequiresRule: true},
		{Code: entities.NotificationGeofenceEnter, Name: "Entrada a geocerca", Level: entities.NotificationLevelInfo, DefaultEnabled: true, RequiresRule: true},
		{Code: entities.NotificationGeofenceExit, Name: "Salida de geocerca", Level: entities.NotificationLevelWarning, DefaultEnabled: true, RequiresRule: true},
		{Code: entities.NotificationOutOfSchedule, Name: "Movimiento fuera de horario", Level: entities.NotificationLevelWarning, DefaultEnabled: true, RequiresRule: true},
	}

	for _, notificationType := range notificationTypes {
		var count int64
		if err := db.Model(&entities.NotificationType{}).Where("code = ?", notificationType.Code).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		row := notificationType
		// Select("*") evita que GORM omita DefaultEnabled=false y aplique el default:true de la columna.
		if err := db.Select("*").Create(&row).Error; err != nil {
			return fmt.Errorf("sembrando tipo de notificación %s: %w", notificationType.Code, err)
		}
	}
	return nil
}
