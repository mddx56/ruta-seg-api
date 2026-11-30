package service

import (
	"errors"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/geofence/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/geofence/repository"
)

func floatPointer(value float64) *float64 { return &value }

func stringPointer(value string) *string { return &value }

func triangle() []repository.Point {
	return []repository.Point{{Latitude: -17.78, Longitude: -63.18}, {Latitude: -17.79, Longitude: -63.18}, {Latitude: -17.79, Longitude: -63.17}}
}

func TestValidateWrite(t *testing.T) {
	tests := []struct {
		name    string
		write   repository.GeofenceWrite
		invalid bool
	}{
		{"círculo válido", repository.GeofenceWrite{Name: "Plaza", Type: entities.GeofenceShapeCircle, Radius: floatPointer(150), Points: triangle()[:1]}, false},
		{"círculo sin radio", repository.GeofenceWrite{Name: "Plaza", Type: entities.GeofenceShapeCircle, Points: triangle()[:1]}, true},
		{"círculo con radio gigante", repository.GeofenceWrite{Name: "Plaza", Type: entities.GeofenceShapeCircle, Radius: floatPointer(60000), Points: triangle()[:1]}, true},
		{"círculo con varios puntos", repository.GeofenceWrite{Name: "Plaza", Type: entities.GeofenceShapeCircle, Radius: floatPointer(100), Points: triangle()}, true},
		{"polígono válido", repository.GeofenceWrite{Name: "Zona", Type: entities.GeofenceShapePolygon, Points: triangle()}, false},
		{"polígono con dos vértices", repository.GeofenceWrite{Name: "Zona", Type: entities.GeofenceShapePolygon, Points: triangle()[:2]}, true},
		{"latitud fuera de rango", repository.GeofenceWrite{Name: "Zona", Type: entities.GeofenceShapePolygon, Points: []repository.Point{{Latitude: 91, Longitude: 0}, {Latitude: 1, Longitude: 1}, {Latitude: 2, Longitude: 2}}}, true},
		{"sin nombre", repository.GeofenceWrite{Type: entities.GeofenceShapePolygon, Points: triangle()}, true},
		{"color inválido", repository.GeofenceWrite{Name: "Zona", Color: stringPointer("rojo"), Type: entities.GeofenceShapePolygon, Points: triangle()}, true},
		{"color válido", repository.GeofenceWrite{Name: "Zona", Color: stringPointer("#FF0000"), Type: entities.GeofenceShapePolygon, Points: triangle()}, false},
		{"tipo desconocido", repository.GeofenceWrite{Name: "Zona", Type: "LINE", Points: triangle()}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateWrite(test.write)
			if test.invalid {
				if !errors.Is(err, dto.ErrInvalidGeofence) {
					t.Fatalf("se esperaba ErrInvalidGeofence, llegó %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("no se esperaba error: %v", err)
			}
		})
	}
}

func TestToPointsOrdersBySequence(t *testing.T) {
	points := toPoints([]dto.GeofencePointRequest{
		{Latitude: 3, Longitude: 3, Sequence: 3},
		{Latitude: 1, Longitude: 1, Sequence: 1},
		{Latitude: 2, Longitude: 2, Sequence: 2},
	})
	for index, expected := range []float64{1, 2, 3} {
		if points[index].Latitude != expected {
			t.Fatalf("posición %d: latitud %v, se esperaba %v", index, points[index].Latitude, expected)
		}
	}
}

func TestPolygonWKTClosesRing(t *testing.T) {
	wkt := repository.PolygonWKT(triangle())
	expected := "POLYGON((-63.18000000 -17.78000000, -63.18000000 -17.79000000, -63.17000000 -17.79000000, -63.18000000 -17.78000000))"
	if wkt != expected {
		t.Fatalf("WKT %q, se esperaba %q", wkt, expected)
	}

	closed := append(triangle(), triangle()[0])
	if repository.PolygonWKT(closed) != expected {
		t.Fatal("un anillo ya cerrado no debe repetir el vértice inicial")
	}
}
