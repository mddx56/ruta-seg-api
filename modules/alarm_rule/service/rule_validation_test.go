package service

import (
	"errors"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/dto"
	"github.com/google/uuid"
)

func textPointer(value string) *string { return &value }

func numberPointer(value float64) *float64 { return &value }

func TestValidateRule(t *testing.T) {
	geofence := uuid.New()
	tests := []struct {
		name    string
		request dto.AlarmRuleRequest
		invalid bool
	}{
		{"velocidad válida", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationSpeedExceeded, SpeedLimit: numberPointer(80)}, false},
		{"velocidad sin límite", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationSpeedExceeded}, true},
		{"velocidad absurda", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationSpeedExceeded, SpeedLimit: numberPointer(900)}, true},
		{"entrada con geocerca", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationGeofenceEnter, GeofenceID: &geofence}, false},
		{"salida sin geocerca", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationGeofenceExit}, true},
		{"horario válido", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationOutOfSchedule, TimeStart: textPointer("08:00"), TimeEnd: textPointer("18:30")}, false},
		{"horario sin fin", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationOutOfSchedule, TimeStart: textPointer("08:00")}, true},
		{"horario requerido", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationOutOfSchedule}, true},
		{"horario con hora inválida", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationOutOfSchedule, TimeStart: textPointer("25:00"), TimeEnd: textPointer("18:00")}, true},
		{"horario igual", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationOutOfSchedule, TimeStart: textPointer("08:00"), TimeEnd: textPointer("08:00")}, true},
		{"días fuera de máscara", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationSpeedExceeded, SpeedLimit: numberPointer(50), DaysOfWeek: 200}, true},
		{"tipo fijo no admite reglas", dto.AlarmRuleRequest{NotificationTypeCode: entities.NotificationLowInternalBattery}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := validateRule(test.request)
			if test.invalid {
				if !errors.Is(err, dto.ErrInvalidRule) {
					t.Fatalf("se esperaba ErrInvalidRule, llegó %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("no se esperaba error: %v", err)
			}
		})
	}
}

func TestValidateRuleNormalizesClockAndDays(t *testing.T) {
	normalized, err := validateRule(dto.AlarmRuleRequest{
		NotificationTypeCode: entities.NotificationOutOfSchedule,
		TimeStart:            textPointer("8:00"),
		TimeEnd:              textPointer("18:30:00"),
	})
	if err != nil || *normalized.timeStart != "08:00:00" || *normalized.timeEnd != "18:30:00" {
		t.Fatalf("8:00 y 18:30:00 deben normalizarse a HH:MM:SS: %+v %v", normalized, err)
	}

	normalized, err = validateRule(dto.AlarmRuleRequest{
		NotificationTypeCode: entities.NotificationOutOfSchedule,
		TimeStart:            textPointer("08:00"),
		TimeEnd:              textPointer("18:30"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if *normalized.timeStart != "08:00:00" || *normalized.timeEnd != "18:30:00" || normalized.daysOfWeek != dto.AllDaysMask {
		t.Fatalf("normalización inesperada: %+v", normalized)
	}
	if *ClockLabel(normalized.timeStart) != "08:00" {
		t.Fatal("la etiqueta debe mostrar HH:MM")
	}
}

func TestUniqueIMEIs(t *testing.T) {
	unique := uniqueIMEIs([]string{"1", "2", "1", "", "3", "2"})
	if len(unique) != 3 || unique[0] != "1" || unique[1] != "2" || unique[2] != "3" {
		t.Fatalf("resultado inesperado: %v", unique)
	}
}
