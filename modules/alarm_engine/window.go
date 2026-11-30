package alarmengine

import (
	"strconv"
	"strings"
	"time"
)

const allDaysMask = 127

// Window es una franja horaria con días de la semana (lunes=1 ... domingo=64).
// Si StartMinute y EndMinute son nulos, la franja es todo el día.
type Window struct {
	HasTime     bool
	StartMinute int
	EndMinute   int
	DaysMask    int
}

func dayBit(local time.Time) int {
	return 1 << ((int(local.Weekday()) + 6) % 7)
}

// Allows indica si el instante cae dentro de la franja; admite franjas que cruzan la medianoche.
func (w Window) Allows(local time.Time) bool {
	mask := w.DaysMask
	if mask == 0 {
		mask = allDaysMask
	}
	if mask&dayBit(local) == 0 {
		return false
	}
	if !w.HasTime {
		return true
	}
	minute := local.Hour()*60 + local.Minute()
	if w.StartMinute < w.EndMinute {
		return minute >= w.StartMinute && minute < w.EndMinute
	}
	return minute >= w.StartMinute || minute < w.EndMinute
}

// parseClockMinutes convierte HH:MM[:SS] a minutos desde medianoche.
func parseClockMinutes(value *string) (int, bool) {
	if value == nil {
		return 0, false
	}
	parts := strings.Split(strings.TrimSpace(*value), ":")
	if len(parts) < 2 {
		return 0, false
	}
	hours, errHours := strconv.Atoi(parts[0])
	minutes, errMinutes := strconv.Atoi(parts[1])
	if errHours != nil || errMinutes != nil || hours < 0 || hours > 23 || minutes < 0 || minutes > 59 {
		return 0, false
	}
	return hours*60 + minutes, true
}

func newWindow(start, end *string, daysMask int) Window {
	window := Window{DaysMask: daysMask}
	startMinute, hasStart := parseClockMinutes(start)
	endMinute, hasEnd := parseClockMinutes(end)
	if hasStart && hasEnd {
		window.HasTime = true
		window.StartMinute = startMinute
		window.EndMinute = endMinute
	}
	return window
}
