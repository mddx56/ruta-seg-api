package query

import "testing"

func TestParseBool(t *testing.T) {
	cases := map[string][2]bool{"true": {true, true}, "false": {false, true}, "": {false, false}, "x": {false, false}}
	for input, want := range cases {
		value, ok := parseBool(input)
		if value != want[0] || ok != want[1] {
			t.Errorf("parseBool(%q) = %v, %v", input, value, ok)
		}
	}
}

func TestSearchIsHandledByApplyFilters(t *testing.T) {
	if fields := (&UserFilter{}).GetSearchFields(); len(fields) != 0 {
		t.Error("la búsqueda propia de la librería debe quedar desactivada para que el total coincida")
	}
}
