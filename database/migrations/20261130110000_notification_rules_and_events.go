package migrations

import (
	"fmt"

	"github.com/Caknoooo/go-gin-clean-starter/database"
	"gorm.io/gorm"
)

const insertRuleTypes = `
INSERT INTO notification_types (id, code, name, level, default_enabled, mandatory, requires_rule, status, created_at, updated_at)
SELECT uuid_generate_v4(), v.code, v.name, v.level, true, false, true, true, now(), now()
FROM (VALUES
	('SPEED_EXCEEDED', 'Exceso de velocidad', 'warning'),
	('GEOFENCE_ENTER', 'Entrada a geocerca', 'info'),
	('GEOFENCE_EXIT', 'Salida de geocerca', 'warning'),
	('OUT_OF_SCHEDULE', 'Movimiento fuera de horario', 'warning')
) AS v(code, name, level)
WHERE NOT EXISTS (SELECT 1 FROM notification_types t WHERE t.code = v.code)`

func init() {
	database.RegisterMigration("20261130110000_notification_rules_and_events", Up20261130110000NotificationRulesAndEvents, Down20261130110000NotificationRulesAndEvents)
}

func Up20261130110000NotificationRulesAndEvents(db *gorm.DB) error {
	statements := []string{
		`ALTER TABLE notification_types ADD COLUMN IF NOT EXISTS requires_rule boolean NOT NULL DEFAULT false`,
		insertRuleTypes,
		`ALTER TABLE alarm_rules ADD COLUMN IF NOT EXISTS notification_type_code varchar(50) NOT NULL DEFAULT ''`,
		`DO $$ BEGIN
			IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'alarm_rules' AND column_name = 'alarm_type_id') THEN
				ALTER TABLE alarm_rules ALTER COLUMN alarm_type_id DROP NOT NULL;
			END IF;
		END $$`,
		`CREATE INDEX IF NOT EXISTS idx_notification_events_tenant_time ON notification_events (tenant_id, occurred_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_notification_events_tenant_imei_time ON notification_events (tenant_id, imei, occurred_at DESC)`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("migrando reglas y eventos de notificación: %w", err)
		}
	}
	return nil
}

func Down20261130110000NotificationRulesAndEvents(db *gorm.DB) error {
	statements := []string{
		`DROP INDEX IF EXISTS idx_notification_events_tenant_time`,
		`DROP INDEX IF EXISTS idx_notification_events_tenant_imei_time`,
		`DELETE FROM notification_types WHERE code IN ('SPEED_EXCEEDED', 'GEOFENCE_ENTER', 'GEOFENCE_EXIT', 'OUT_OF_SCHEDULE')`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}
