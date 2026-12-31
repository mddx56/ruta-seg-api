package service

import (
	"encoding/json"

	"github.com/Caknoooo/go-gin-clean-starter/modules/position/dto"
	"github.com/Caknoooo/go-gin-clean-starter/providers/devicestate"
	"github.com/Caknoooo/go-gin-clean-starter/providers/websocket"
)

// BuildBroadcastData arma el evento en vivo de una posición recién guardada, venga por HTTP o por gRPC.
func BuildBroadcastData(position dto.PositionResponse, vehicleID string) websocket.DevicePositionData {
	var attributes struct {
		Battery       *float64 `json:"battery"`
		Ignition      *bool    `json:"ignition"`
		Satellites    *int     `json:"satellites"`
		GPSFixed      *bool    `json:"gps_fixed"`
		ClockAdjusted bool     `json:"clock_adjusted"`
	}
	if position.Attributes != nil {
		_ = json.Unmarshal([]byte(*position.Attributes), &attributes)
	}

	return websocket.DevicePositionData{
		IMEI:       position.Imei,
		VehicleID:  vehicleID,
		Latitude:   position.Latitude,
		Longitude:  position.Longitude,
		Speed:      position.Speed,
		Course:     position.Course,
		DeviceTime: position.DeviceTime,
		ServerTime: position.ServerTime,
		Battery:    attributes.Battery,
		Ignition:   attributes.Ignition,
		Satellites: attributes.Satellites,
		GPS:        devicestate.GPSState(attributes.GPSFixed, attributes.ClockAdjusted),
	}
}
