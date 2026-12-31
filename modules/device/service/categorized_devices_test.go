package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/modules/device/repository"
	"github.com/Caknoooo/go-gin-clean-starter/providers/devicestate"
)

type fakeDeviceRepository struct {
	repository.DeviceRepository
	rows []repository.DeviceStatusRow
}

func (f fakeDeviceRepository) GetDevicesWithLastPosition(context.Context, string, bool) ([]repository.DeviceStatusRow, error) {
	return f.rows, nil
}

type slowRepository struct {
	fakeDeviceRepository
	readAt *time.Time
}

func (s slowRepository) GetDevicesWithLastPosition(ctx context.Context, userID string, isAdmin bool) ([]repository.DeviceStatusRow, error) {
	*s.readAt = time.Now()
	time.Sleep(20 * time.Millisecond)
	return s.fakeDeviceRepository.GetDevicesWithLastPosition(ctx, userID, isAdmin)
}

// Un evento en vivo emitido mientras se leen los datos debe ganarle a esta foto.
func TestGetCategorizedDevicesStampsBeforeReading(t *testing.T) {
	readAt := time.Time{}
	rows := fakeDeviceRepository{rows: []repository.DeviceStatusRow{{IMEI: "1"}}}
	service := &deviceService{repo: slowRepository{fakeDeviceRepository: rows, readAt: &readAt}}
	devices, err := service.GetCategorizedDevices(context.Background(), "u1", true)
	if err != nil {
		t.Fatal(err)
	}
	if devices[0].ComputedAt.After(readAt) {
		t.Errorf("computed_at %v es posterior a la lectura %v", devices[0].ComputedAt, readAt)
	}
}

type fakePresence struct {
	lastSeen     map[string]time.Time
	ignitions    map[string]bool
	ignitionsErr error
}

func (f fakePresence) LastSeen(context.Context, []string) map[string]time.Time { return f.lastSeen }
func (f fakePresence) All(context.Context) (map[string]time.Time, error)       { return f.lastSeen, nil }
func (f fakePresence) Ignitions(context.Context, []string) (map[string]bool, error) {
	return f.ignitions, f.ignitionsErr
}

func TestGetCategorizedDevicesUsesLatestIgnition(t *testing.T) {
	now := time.Now()
	positionTime := now.Add(-time.Hour)
	ignitionOff, ignitionOn := `{"ignition":false}`, `{"ignition":true}`
	rows := []repository.DeviceStatusRow{
		{IMEI: "latido-encendido", ServerTime: &positionTime, Attributes: &ignitionOff},
		{IMEI: "latido-apagado", ServerTime: &positionTime, Attributes: &ignitionOn},
		{IMEI: "sin-dato-en-redis", ServerTime: &positionTime, Attributes: &ignitionOn},
		{IMEI: "nunca-visto"},
	}
	seen := map[string]time.Time{"latido-encendido": now, "latido-apagado": now, "sin-dato-en-redis": now}

	cases := map[string]struct {
		presence fakePresence
		want     []string
	}{
		"con redis": {
			fakePresence{lastSeen: seen, ignitions: map[string]bool{"latido-encendido": true, "latido-apagado": false}},
			[]string{"idling", "parked", "idling", "offline"},
		},
		"si falla el encendido usa el de la ubicación": {
			fakePresence{lastSeen: seen, ignitionsErr: errors.New("redis caído")},
			[]string{"parked", "idling", "idling", "offline"},
		},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			service := &deviceService{
				repo: fakeDeviceRepository{rows: rows}, presence: testCase.presence,
				stateConfig: devicestate.Config{OfflineAfter: 400 * time.Second, FreshPositionWithin: 60 * time.Second},
			}
			devices, err := service.GetCategorizedDevices(context.Background(), "u1", true)
			if err != nil {
				t.Fatal(err)
			}
			for index, device := range devices {
				if device.Category != testCase.want[index] || device.Online != (device.Category != "offline") || device.ComputedAt.IsZero() {
					t.Errorf("%s: salió %+v", device.IMEI, device)
				}
			}

			payload, _ := json.Marshal(devices[0])
			var fields map[string]any
			_ = json.Unmarshal(payload, &fields)
			for _, field := range []string{
				"imei", "placa", "make", "model", "color", "latitude", "longitude", "speed", "course", "device_time",
				"category", "battery", "ignition", "server_time", "last_seen", "online", "movement", "gps",
			} {
				if _, ok := fields[field]; !ok {
					t.Errorf("falta el campo %s", field)
				}
			}
		})
	}
}
