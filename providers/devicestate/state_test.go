package devicestate

import (
	"testing"
	"time"
)

func TestCompute(t *testing.T) {
	config := Config{OfflineAfter: 400 * time.Second, FreshPositionWithin: 60 * time.Second}
	now := time.Date(2026, 11, 28, 15, 0, 0, 0, time.UTC)
	ago := func(seconds int) time.Time { return now.Add(-time.Duration(seconds) * time.Second) }
	on, off := true, false

	cases := []struct {
		name         string
		input        Input
		wantOnline   bool
		wantCategory string
		wantMovement string
	}{
		{"en movimiento", Input{LastSeen: ago(5), PositionServerTime: ago(5), Speed: 40}, true, CategoryLive, CategoryLive},
		{"detenido con motor", Input{LastSeen: ago(5), PositionServerTime: ago(5), Ignition: &on}, true, CategoryIdling, CategoryIdling},
		{"estacionado", Input{LastSeen: ago(5), PositionServerTime: ago(5)}, true, CategoryParked, CategoryParked},
		{"solo latidos recientes", Input{LastSeen: ago(30), PositionServerTime: ago(300)}, true, CategoryParked, MovementNoPosition},
		{"latido cada 180 s sigue online", Input{LastSeen: ago(179), PositionServerTime: ago(900)}, true, CategoryParked, MovementNoPosition},
		{"solo latidos con motor encendido", Input{LastSeen: ago(30), PositionServerTime: ago(300), Speed: 40, Ignition: &on}, true, CategoryIdling, MovementNoPosition},
		{"solo latidos con motor apagado hace 7 días", Input{LastSeen: ago(30), PositionServerTime: ago(7 * 24 * 3600), Ignition: &off}, true, CategoryParked, MovementNoPosition},
		{"conectado sin ubicación nunca", Input{LastSeen: ago(30), Ignition: &off}, true, CategoryParked, MovementNoPosition},
		{"sin señal con motor encendido", Input{LastSeen: ago(420), PositionServerTime: ago(420), Ignition: &on}, false, CategoryOffline, MovementNoPosition},
		{"sin señal 7 minutos", Input{LastSeen: ago(420), PositionServerTime: ago(420)}, false, CategoryOffline, MovementNoPosition},
		{"nunca visto", Input{}, false, CategoryOffline, MovementNoPosition},
		{"sin last_seen usa la posición", Input{PositionServerTime: ago(10), Speed: 20}, true, CategoryLive, CategoryLive},
		{"posición más nueva que last_seen", Input{LastSeen: ago(900), PositionServerTime: ago(2)}, true, CategoryParked, CategoryParked},
	}

	for _, testCase := range cases {
		testCase.input.Now = now
		got := config.Compute(testCase.input)
		if got.Online != testCase.wantOnline || got.Category != testCase.wantCategory || got.Movement != testCase.wantMovement {
			t.Errorf("%s: obtuvo online=%v categoría=%s movimiento=%s", testCase.name, got.Online, got.Category, got.Movement)
		}
	}
}

func TestGPSState(t *testing.T) {
	config := Config{OfflineAfter: time.Minute, FreshPositionWithin: time.Minute}
	fixed, notFixed := true, false

	cases := map[string]Input{
		GPSFix:           {GPSFixed: &fixed},
		GPSNoFix:         {GPSFixed: &notFixed},
		GPSClockAdjusted: {GPSFixed: &fixed, ClockAdjusted: true},
		GPSUnknown:       {},
	}
	for want, input := range cases {
		if got := config.Compute(input).GPS; got != want {
			t.Errorf("GPS esperado %s, obtuvo %s", want, got)
		}
	}
}
