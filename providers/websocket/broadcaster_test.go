package websocket

import (
	"encoding/json"
	"testing"
	"time"
)

func TestBroadcastPositionKeepsContract(t *testing.T) {
	on, off := true, false
	battery, satellites := 80.0, 9
	cases := []struct {
		name         string
		speed        int
		ignition     *bool
		wantCategory string
	}{
		{"en movimiento", 40, &on, "live"},
		{"en el límite no es movimiento", 5, &off, "parked"},
		{"detenido", 0, &on, "idling"},
		{"motor desconocido", 0, nil, "parked"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			hub := &Hub{Broadcast: make(chan *Message, 1)}
			now := time.Now()
			NewWebsocketService(hub, nil, sweepConfig).BroadcastPosition("t1", []string{"u1"}, DevicePositionData{
				IMEI: sweepIMEI, VehicleID: "v1", Latitude: -17.78, Longitude: -63.18, Speed: testCase.speed, Course: 90,
				DeviceTime: now, ServerTime: now, Battery: &battery, Ignition: testCase.ignition, Satellites: &satellites,
			})

			message := <-hub.Broadcast
			data := decodeEvent(t, message)
			if data.Category != testCase.wantCategory || !data.Online || !data.ServerTime.Equal(now) {
				t.Errorf("salió %+v", data)
			}

			var raw struct {
				Event string         `json:"event"`
				Data  map[string]any `json:"data"`
			}
			if err := json.Unmarshal(message.Payload, &raw); err != nil {
				t.Fatal(err)
			}
			if raw.Event != "DEVICE_UPDATED" {
				t.Errorf("evento inesperado %q", raw.Event)
			}
			for _, field := range []string{
				"imei", "vehicle_id", "latitude", "longitude", "speed", "course", "device_time", "server_time",
				"battery", "satellites", "category", "online", "last_seen", "movement", "computed_at",
			} {
				if _, ok := raw.Data[field]; !ok {
					t.Errorf("falta el campo %s", field)
				}
			}
			if _, ok := raw.Data["ignition"]; ok != (testCase.ignition != nil) {
				t.Errorf("ignition solo debe viajar cuando se conoce")
			}
		})
	}
}
