package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/dto"
)

const (
	maxSpeedLimitKmh = 300.0
	clockLayout      = "15:04"
	clockLayoutFull  = "15:04:05"
)

// ruleShape declara los parámetros obligatorios de cada tipo; un tipo nuevo se agrega aquí y en el motor.
type ruleShape struct {
	needsSpeedLimit bool
	needsGeofence   bool
	needsWindow     bool
}

var ruleShapes = map[string]ruleShape{
	entities.NotificationSpeedExceeded: {needsSpeedLimit: true},
	entities.NotificationGeofenceEnter: {needsGeofence: true},
	entities.NotificationGeofenceExit:  {needsGeofence: true},
	entities.NotificationOutOfSchedule: {needsWindow: true},
}

func invalidRule(format string, args ...any) error {
	return fmt.Errorf("%w: %s", dto.ErrInvalidRule, fmt.Sprintf(format, args...))
}

// normalizeClock acepta HH:MM o HH:MM:SS y devuelve HH:MM:SS.
func normalizeClock(raw *string) (*string, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	value := strings.TrimSpace(*raw)
	parsed, err := time.Parse(clockLayoutFull, value)
	if err != nil {
		parsed, err = time.Parse(clockLayout, value)
		if err != nil {
			return nil, invalidRule("hora inválida %q, use HH:MM", value)
		}
	}
	formatted := parsed.Format(clockLayoutFull)
	return &formatted, nil
}

// ClockLabel devuelve HH:MM para mostrar.
func ClockLabel(value *string) *string {
	if value == nil || len(*value) < 5 {
		return value
	}
	label := (*value)[:5]
	return &label
}

type normalizedRule struct {
	timeStart  *string
	timeEnd    *string
	daysOfWeek int
}

func validateRule(req dto.AlarmRuleRequest) (normalizedRule, error) {
	shape, known := ruleShapes[req.NotificationTypeCode]
	if !known {
		return normalizedRule{}, invalidRule("el tipo %q no admite reglas", req.NotificationTypeCode)
	}

	if shape.needsSpeedLimit && (req.SpeedLimit == nil || *req.SpeedLimit <= 0 || *req.SpeedLimit > maxSpeedLimitKmh) {
		return normalizedRule{}, invalidRule("el límite de velocidad debe estar entre 1 y %.0f km/h", maxSpeedLimitKmh)
	}
	if shape.needsGeofence && req.GeofenceID == nil {
		return normalizedRule{}, invalidRule("seleccione una geocerca")
	}

	start, err := normalizeClock(req.TimeStart)
	if err != nil {
		return normalizedRule{}, err
	}
	end, err := normalizeClock(req.TimeEnd)
	if err != nil {
		return normalizedRule{}, err
	}
	if (start == nil) != (end == nil) {
		return normalizedRule{}, invalidRule("indique hora de inicio y de fin, o ninguna")
	}
	if shape.needsWindow && start == nil {
		return normalizedRule{}, invalidRule("indique el horario permitido")
	}
	if start != nil && *start == *end {
		return normalizedRule{}, invalidRule("el horario de inicio y de fin no pueden ser iguales")
	}

	days := req.DaysOfWeek
	if days == 0 {
		days = dto.AllDaysMask
	}
	if days < 1 || days > dto.AllDaysMask {
		return normalizedRule{}, invalidRule("los días deben ser una máscara entre 1 y %d", dto.AllDaysMask)
	}

	return normalizedRule{timeStart: start, timeEnd: end, daysOfWeek: days}, nil
}
