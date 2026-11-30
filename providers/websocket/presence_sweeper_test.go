package websocket

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

type fakeLiveness struct {
	payload []byte
	ok      bool
}

func (f fakeLiveness) Touch(context.Context, string, []byte) error { return nil }
func (f fakeLiveness) GetLastEventPayload(context.Context, string) ([]byte, bool) {
	return f.payload, f.ok
}

func snapshotPayload(t *testing.T) []byte {
	t.Helper()
	payload, err := json.Marshal(DevicePositionEvent{
		Event: "DEVICE_UPDATED",
		Data:  DevicePositionData{IMEI: "123", Category: "live", Online: true, DeviceTime: time.Now()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestPublishPresenceChangeOffline(t *testing.T) {
	hub := &Hub{Broadcast: make(chan *Message, 1)}
	lookup := func(context.Context, string) (DeviceOwnerInfo, bool) {
		return DeviceOwnerInfo{UserID: "u1", VehicleID: "v1", TenantID: "t1"}, true
	}

	publishPresenceChange(context.Background(), fakeLiveness{payload: snapshotPayload(t), ok: true}, lookup, hub, "123", false)

	select {
	case message := <-hub.Broadcast:
		var event DevicePositionEvent
		if err := json.Unmarshal(message.Payload, &event); err != nil {
			t.Fatal(err)
		}
		if event.Data.Category != "offline" || event.Data.Online {
			t.Errorf("debe salir offline, salió %+v", event.Data)
		}
		if message.TenantID != "t1" || len(message.TargetUsers) != 1 || message.TargetUsers[0] != "u1" || message.VehicleID != "v1" {
			t.Errorf("destinatario incorrecto: %+v", message)
		}
	default:
		t.Fatal("no se publicó el evento")
	}
}

func TestPublishPresenceChangeBackOnlineIsParked(t *testing.T) {
	hub := &Hub{Broadcast: make(chan *Message, 1)}
	lookup := func(context.Context, string) (DeviceOwnerInfo, bool) {
		return DeviceOwnerInfo{UserID: "u1", TenantID: "t1"}, true
	}

	publishPresenceChange(context.Background(), fakeLiveness{payload: snapshotPayload(t), ok: true}, lookup, hub, "123", true)

	message := <-hub.Broadcast
	var event DevicePositionEvent
	_ = json.Unmarshal(message.Payload, &event)
	if event.Data.Category != "parked" || !event.Data.Online {
		t.Errorf("al volver online sin posición nueva debe quedar parked, salió %+v", event.Data)
	}
}

func TestPublishPresenceChangeWithoutOwnerDoesNotPublish(t *testing.T) {
	hub := &Hub{Broadcast: make(chan *Message, 1)}
	lookup := func(context.Context, string) (DeviceOwnerInfo, bool) { return DeviceOwnerInfo{}, false }

	publishPresenceChange(context.Background(), fakeLiveness{payload: snapshotPayload(t), ok: true}, lookup, hub, "123", false)

	select {
	case <-hub.Broadcast:
		t.Fatal("sin dueño ni tenant no debe publicarse")
	default:
	}
}
