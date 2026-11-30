package query

import "testing"

func TestSearchFieldsAreHandledByApplyFilters(t *testing.T) {
	if fields := (&VehicleFilter{}).GetSearchFields(); len(fields) != 0 {
		t.Error("la búsqueda propia de la librería debe quedar desactivada para que el total coincida")
	}
}
