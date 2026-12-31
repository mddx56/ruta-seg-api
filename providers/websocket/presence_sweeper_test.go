package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/providers/devicestate"
)

const sweepIMEI = "123"

var sweepConfig = devicestate.Config{OfflineAfter: 400 * time.Second, FreshPositionWithin: 60 * time.Second}

type fakeLiveness struct{ payloads map[string][]byte }

func (f fakeLiveness) Touch(context.Context, string, []byte) error { return nil }
func (f fakeLiveness) LastEventPayloads(context.Context, []string) (map[string][]byte, error) {
	return f.payloads, nil
}

type fakePresence struct {
	lastSeen     time.Time
	ignitions    map[string]bool
	ignitionsErr error
}

func (f fakePresence) LastSeen(context.Context, []string) map[string]time.Time { return nil }
func (f fakePresence) All(context.Context) (map[string]time.Time, error) {
	return map[string]time.Time{sweepIMEI: f.lastSeen}, nil
}
func (f fakePresence) Ignitions(context.Context, []string) (map[string]bool, error) {
	return f.ignitions, f.ignitionsErr
}

func ownerFound(context.Context, string) (DeviceOwnerInfo, bool) {
	return DeviceOwnerInfo{UserID: "u1", VehicleID: "v1", TenantID: "t1"}, true
}

func snapshotOf(t *testing.T, category string, ignition *bool, positionAge time.Duration) fakeLiveness {
	t.Helper()
	payload, err := json.Marshal(DevicePositionEvent{
		Event: "DEVICE_UPDATED",
		Data: DevicePositionData{
			IMEI: sweepIMEI, Latitude: -17.78, Longitude: -63.18, Category: category, Online: category != devicestate.CategoryOffline,
			Ignition: ignition, ServerTime: time.Now().Add(-positionAge), GPS: devicestate.GPSFix,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return fakeLiveness{payloads: map[string][]byte{sweepIMEI: payload}}
}

func sweep(t *testing.T, presence fakePresence, liveness fakeLiveness, lookup DeviceOwnerLookup, known map[string]deviceStatus) *Message {
	t.Helper()
	hub := &Hub{Broadcast: make(chan *Message, 1)}
	sweepPresence(context.Background(), presence, liveness, lookup, hub, sweepConfig, known)
	select {
	case message := <-hub.Broadcast:
		return message
	default:
		return nil
	}
}

func decodeEvent(t *testing.T, message *Message) DevicePositionData {
	t.Helper()
	if message == nil {
		t.Fatal("no se publicó el evento")
	}
	var event DevicePositionEvent
	if err := json.Unmarshal(message.Payload, &event); err != nil {
		t.Fatal(err)
	}
	return event.Data
}

func TestSweepPublishesStateChanges(t *testing.T) {
	on, off := true, false
	cases := []struct {
		name         string
		snapshot     fakeLiveness
		lastSeenAge  time.Duration
		ignition     bool
		wantCategory string
	}{
		{"pierde conexión", snapshotOf(t, "parked", &off, 420*time.Second), 420 * time.Second, false, "offline"},
		{"reconecta con motor apagado", snapshotOf(t, "offline", &off, time.Hour), time.Second, false, "parked"},
		{"reconecta con motor encendido", snapshotOf(t, "offline", &off, time.Hour), time.Second, true, "idling"},
		{"latido enciende el motor", snapshotOf(t, "parked", &off, time.Hour), time.Second, true, "idling"},
		{"latido apaga el motor", snapshotOf(t, "idling", &on, time.Hour), time.Second, false, "parked"},
		{"deja de mandar ubicación", snapshotOf(t, "live", &on, 61*time.Second), time.Second, true, "idling"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			presence := fakePresence{lastSeen: time.Now().Add(-testCase.lastSeenAge), ignitions: map[string]bool{sweepIMEI: testCase.ignition}}
			known := map[string]deviceStatus{}

			message := sweep(t, presence, testCase.snapshot, ownerFound, known)
			data := decodeEvent(t, message)

			if data.Category != testCase.wantCategory || data.Online != (testCase.wantCategory != "offline") {
				t.Errorf("salió category=%s online=%v", data.Category, data.Online)
			}
			if data.Latitude != -17.78 || data.Longitude != -63.18 || data.GPS != devicestate.GPSFix {
				t.Errorf("debe conservar la última ubicación, salió %+v", data)
			}
			if data.ComputedAt.IsZero() || !data.ServerTime.Before(data.ComputedAt) {
				t.Errorf("server_time debe seguir siendo la hora de la ubicación: %+v", data)
			}
			if message.TenantID != "t1" || message.TargetUsers[0] != "u1" || message.VehicleID != "v1" {
				t.Errorf("destinatario incorrecto: %+v", message)
			}
			if repeated := sweep(t, presence, testCase.snapshot, ownerFound, known); repeated != nil {
				t.Error("el segundo barrido no debe repetir el aviso")
			}
		})
	}
}

type slowLiveness struct {
	fakeLiveness
	readAt *time.Time
}

func (s slowLiveness) LastEventPayloads(ctx context.Context, imeis []string) (map[string][]byte, error) {
	time.Sleep(20 * time.Millisecond)
	*s.readAt = time.Now()
	return s.fakeLiveness.LastEventPayloads(ctx, imeis)
}

func TestSweepStampsBeforeReading(t *testing.T) {
	off := false
	readAt := time.Time{}
	liveness := slowLiveness{fakeLiveness: snapshotOf(t, "parked", &off, time.Hour), readAt: &readAt}
	hub := &Hub{Broadcast: make(chan *Message, 1)}
	presence := fakePresence{lastSeen: time.Now(), ignitions: map[string]bool{sweepIMEI: true}}

	sweepPresence(context.Background(), presence, liveness, ownerFound, hub, sweepConfig, map[string]deviceStatus{})

	if data := decodeEvent(t, <-hub.Broadcast); !data.ComputedAt.Before(readAt) {
		t.Errorf("computed_at %v no es anterior a la lectura %v", data.ComputedAt, readAt)
	}
}

func TestSweepDoesNotPublish(t *testing.T) {
	off := false
	parked := snapshotOf(t, "parked", &off, time.Hour)
	turnedOn := fakePresence{lastSeen: time.Now(), ignitions: map[string]bool{sweepIMEI: true}}
	noOwner := func(context.Context, string) (DeviceOwnerInfo, bool) { return DeviceOwnerInfo{}, false }

	cases := []struct {
		name     string
		presence fakePresence
		liveness fakeLiveness
		lookup   DeviceOwnerLookup
	}{
		{"sin cambios", fakePresence{lastSeen: time.Now(), ignitions: map[string]bool{sweepIMEI: false}}, parked, ownerFound},
		{"nunca envió ubicación", turnedOn, fakeLiveness{}, ownerFound},
		{"sin dueño", turnedOn, parked, noOwner},
		{"falla la lectura del encendido", fakePresence{lastSeen: time.Now(), ignitionsErr: errors.New("redis caído")}, parked, ownerFound},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if message := sweep(t, testCase.presence, testCase.liveness, testCase.lookup, map[string]deviceStatus{}); message != nil {
				t.Errorf("no debe publicarse: %s", message.Payload)
			}
		})
	}
}
