package alarmengine

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func boolPointer(value bool) *bool { return &value }

func observationAt(speed float64, local time.Time, inside *bool) Observation {
	return Observation{Position: Position{Speed: speed}, Local: local, Inside: inside}
}

func TestSpeedEvaluatorFiresOncePerEpisode(t *testing.T) {
	rule := Rule{SpeedLimit: 60}
	evaluator := SpeedEvaluator{}
	state := State{}
	var detection *Detection

	state, detection = evaluator.Evaluate(rule, observationAt(80, time.Time{}, nil), state)
	if detection != nil {
		t.Fatal("una sola lectura no debe disparar")
	}
	state, detection = evaluator.Evaluate(rule, observationAt(85, time.Time{}, nil), state)
	if detection == nil || detection.Data["speed"] != "85" || detection.Data["limit"] != "60" {
		t.Fatalf("la segunda lectura sobre el límite debe disparar con datos, llegó %+v", detection)
	}
	state, detection = evaluator.Evaluate(rule, observationAt(90, time.Time{}, nil), state)
	if detection != nil {
		t.Fatal("no debe repetirse dentro del mismo episodio")
	}

	state, _ = evaluator.Evaluate(rule, observationAt(40, time.Time{}, nil), state)
	if (state != State{}) {
		t.Fatalf("al bajar del límite el estado se reinicia, llegó %+v", state)
	}
	state, _ = evaluator.Evaluate(rule, observationAt(80, time.Time{}, nil), state)
	_, detection = evaluator.Evaluate(rule, observationAt(80, time.Time{}, nil), state)
	if detection == nil {
		t.Fatal("un episodio nuevo debe poder disparar de nuevo")
	}
}

func TestGeofenceEnterNeedsConfirmationAndIgnoresFirstReading(t *testing.T) {
	rule := Rule{GeofenceVersion: 1, GeofenceName: "Taller"}
	evaluator := NewGeofenceEnterEvaluator()

	state, detection := evaluator.Evaluate(rule, observationAt(0, time.Time{}, boolPointer(true)), State{})
	if detection != nil {
		t.Fatal("la primera lectura solo fija la referencia, aunque ya esté dentro")
	}

	state = State{Inside: boolPointer(false), Version: 1}
	state, detection = evaluator.Evaluate(rule, observationAt(0, time.Time{}, boolPointer(true)), state)
	if detection != nil {
		t.Fatal("una sola lectura dentro no confirma la entrada")
	}
	_, detection = evaluator.Evaluate(rule, observationAt(0, time.Time{}, boolPointer(true)), state)
	if detection == nil || detection.Data["geofence"] != "Taller" {
		t.Fatalf("la segunda lectura dentro confirma la entrada, llegó %+v", detection)
	}
}

func TestGeofenceEnterIgnoresExitAndRecoversFromNoise(t *testing.T) {
	rule := Rule{GeofenceVersion: 1}
	enter := NewGeofenceEnterEvaluator()
	exit := NewGeofenceExitEvaluator()

	inside := State{Inside: boolPointer(true), Version: 1}
	state, detection := inside, (*Detection)(nil)
	for index := 0; index < confirmations; index++ {
		state, detection = enter.Evaluate(rule, observationAt(0, time.Time{}, boolPointer(false)), state)
	}
	if detection != nil || *state.Inside {
		t.Fatalf("la regla de entrada no dispara al salir pero sí actualiza su referencia: %+v", state)
	}

	state, _ = exit.Evaluate(rule, observationAt(0, time.Time{}, boolPointer(false)), inside)
	state, _ = exit.Evaluate(rule, observationAt(0, time.Time{}, boolPointer(true)), state)
	if state.Streak != 0 {
		t.Fatal("una lectura que vuelve al estado anterior reinicia la confirmación")
	}
}

func TestGeofenceExitFires(t *testing.T) {
	rule := Rule{GeofenceVersion: 1, GeofenceName: "Zona"}
	evaluator := NewGeofenceExitEvaluator()
	state := State{Inside: boolPointer(true), Version: 1}

	var detection *Detection
	for index := 0; index < confirmations; index++ {
		state, detection = evaluator.Evaluate(rule, observationAt(0, time.Time{}, boolPointer(false)), state)
	}
	if detection == nil {
		t.Fatal("la salida confirmada debe disparar")
	}
}

func TestGeofenceVersionChangeResetsReference(t *testing.T) {
	rule := Rule{GeofenceVersion: 2}
	state := State{Inside: boolPointer(true), Version: 1}

	state, detection := NewGeofenceExitEvaluator().Evaluate(rule, observationAt(0, time.Time{}, boolPointer(false)), state)
	if detection != nil || state.Version != 2 || *state.Inside {
		t.Fatalf("una geocerca editada reinicia la referencia sin disparar: %+v", state)
	}
}

func TestGeofenceWithoutZoneAnswerKeepsState(t *testing.T) {
	rule := Rule{GeofenceVersion: 1}
	state := State{Inside: boolPointer(true), Version: 1, Streak: 1}

	next, detection := NewGeofenceExitEvaluator().Evaluate(rule, observationAt(0, time.Time{}, nil), state)
	if detection != nil || !next.equal(state) {
		t.Fatal("sin respuesta de PostGIS no se toca el estado")
	}
}

func TestScheduleEvaluator(t *testing.T) {
	start, end := "08:00:00", "18:00:00"
	rule := Rule{Window: newWindow(&start, &end, 127)}
	evaluator := ScheduleEvaluator{}
	night := time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC)
	day := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

	state, detection := evaluator.Evaluate(rule, observationAt(3, night, nil), State{})
	if detection != nil || state.Streak != 0 {
		t.Fatal("un vehículo casi detenido no cuenta como movimiento")
	}
	state, _ = evaluator.Evaluate(rule, observationAt(30, night, nil), state)
	state, detection = evaluator.Evaluate(rule, observationAt(30, night, nil), state)
	if detection == nil || detection.Data["window"] != "08:00 a 18:00" {
		t.Fatalf("movimiento confirmado fuera de horario debe disparar, llegó %+v", detection)
	}
	state, detection = evaluator.Evaluate(rule, observationAt(30, night, nil), state)
	if detection != nil {
		t.Fatal("una vez por periodo fuera de horario")
	}
	state, _ = evaluator.Evaluate(rule, observationAt(30, day, nil), state)
	if (state != State{}) {
		t.Fatal("volver al horario permitido reinicia el estado")
	}
}

func TestWindowAllows(t *testing.T) {
	night, early := "22:00:00", "06:00:00"
	overnight := newWindow(&night, &early, 127)

	tests := []struct {
		name   string
		window Window
		at     time.Time
		want   bool
	}{
		{"cruza medianoche, 23h", overnight, time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC), true},
		{"cruza medianoche, 03h", overnight, time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC), true},
		{"cruza medianoche, 12h", overnight, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC), false},
		{"solo lunes, un lunes", Window{DaysMask: 1}, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC), true},
		{"solo lunes, un martes", Window{DaysMask: 1}, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), false},
		{"solo domingo, un domingo", Window{DaysMask: 64}, time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC), true},
		{"sin franja y sin máscara", Window{}, time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC), true},
	}
	for _, test := range tests {
		if got := test.window.Allows(test.at); got != test.want {
			t.Errorf("%s: Allows = %v, se esperaba %v", test.name, got, test.want)
		}
	}
}

func TestRuleAppliesTo(t *testing.T) {
	all := Rule{}
	if !all.AppliesTo("123") {
		t.Fatal("una regla sin dispositivos aplica a todos")
	}
	some := Rule{IMEIs: map[string]struct{}{"111": {}}}
	if !some.AppliesTo("111") || some.AppliesTo("222") {
		t.Fatal("una regla con dispositivos solo aplica a esos")
	}
	_ = uuid.Nil
}
