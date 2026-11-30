package service

import "testing"

func TestChangedFieldsKeepsOnlyWhatChanged(t *testing.T) {
	before := map[string]any{"placa": "123ABC", "color": "Rojo", "year": 2020}
	after := map[string]any{"placa": "123ABC", "color": "Azul", "year": 2020}

	previous, current := changedFields(before, after)

	if len(current) != 1 || current["color"] != "Azul" || previous["color"] != "Rojo" {
		t.Errorf("solo debía cambiar el color: antes=%v después=%v", previous, current)
	}
}

func TestChangedFieldsEmptyWhenNothingChanged(t *testing.T) {
	same := map[string]any{"placa": "123ABC"}
	if _, current := changedFields(same, same); len(current) != 0 {
		t.Errorf("sin cambios no debía registrar nada: %v", current)
	}
}
