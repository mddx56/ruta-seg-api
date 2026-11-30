package query

import (
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/google/uuid"
)

func TestSearchIsHandledByApplyFilters(t *testing.T) {
	if fields := (&DeviceInstallationFilter{}).GetSearchFields(); len(fields) != 0 {
		t.Error("la búsqueda propia de la librería debe quedar desactivada para que el total coincida")
	}
}

func TestEnrichFillsOwnerAndModel(t *testing.T) {
	chassis := "ABC123"
	installations := []DeviceInstallation{{
		UserCreation: &entities.User{ID: uuid.New(), Name: "Instalador"},
		Vehicle: &entities.Vehicle{
			Chassis: &chassis,
			User:    &entities.User{ID: uuid.New(), Name: "Dueño", Email: "dueno@correo.com"},
			Model:   &entities.Model{ModelName: "Tundra", Make: &entities.Make{MakeName: "Toyota"}},
		},
	}}

	Enrich(installations)

	got := installations[0]
	if got.CreatedBy == nil || got.CreatedBy.Name != "Instalador" {
		t.Errorf("created_by incorrecto: %+v", got.CreatedBy)
	}
	if got.Owner == nil || got.Owner.Name != "Dueño" {
		t.Errorf("owner incorrecto: %+v", got.Owner)
	}
	if got.VehicleMake != "Toyota" || got.VehicleModel != "Tundra" {
		t.Errorf("marca/modelo incorrectos: %q %q", got.VehicleMake, got.VehicleModel)
	}
	if got.Chassis == nil || *got.Chassis != chassis {
		t.Error("el chasis debe copiarse del vehículo")
	}
}

func TestEnrichToleratesMissingRelations(t *testing.T) {
	installations := []DeviceInstallation{{}}
	Enrich(installations)
	if installations[0].Owner != nil || installations[0].CreatedBy != nil {
		t.Error("sin relaciones no debe inventar datos")
	}
}
