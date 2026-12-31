package service

import (
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/modules/position/dto"
	"github.com/Caknoooo/go-gin-clean-starter/providers/devicestate"
)

func TestBuildBroadcastData(t *testing.T) {
	attributes := `{"battery":80,"ignition":true,"satellites":9,"gps_fixed":true,"clock_adjusted":false}`
	data := BuildBroadcastData(dto.PositionResponse{Imei: "123", Speed: 12, Attributes: &attributes}, "v1")

	if data.IMEI != "123" || data.VehicleID != "v1" || data.Speed != 12 || data.GPS != devicestate.GPSFix {
		t.Errorf("salió %+v", data)
	}
	if data.Battery == nil || *data.Battery != 80 || data.Ignition == nil || !*data.Ignition || data.Satellites == nil || *data.Satellites != 9 {
		t.Errorf("atributos incorrectos: %+v", data)
	}
}

func TestBuildBroadcastDataWithoutAttributes(t *testing.T) {
	data := BuildBroadcastData(dto.PositionResponse{Imei: "123"}, "")

	if data.Battery != nil || data.Ignition != nil || data.Satellites != nil || data.GPS != devicestate.GPSUnknown {
		t.Errorf("sin atributos no se inventa nada, salió %+v", data)
	}
}
