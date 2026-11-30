package alarmengine

import (
	"strconv"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
)

const (
	// confirmations: posiciones consecutivas que deben confirmar una condición antes de disparar.
	confirmations = 2
	// scheduleMovingSpeedKmh: por debajo de esto el vehículo se considera detenido (ruido del GPS).
	scheduleMovingSpeedKmh = 5.0
)

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', 0, 64)
}

// SpeedEvaluator dispara una vez por episodio de exceso de velocidad.
type SpeedEvaluator struct{}

func (SpeedEvaluator) Code() string    { return entities.NotificationSpeedExceeded }
func (SpeedEvaluator) NeedsZone() bool { return false }

func (SpeedEvaluator) Evaluate(rule Rule, observation Observation, state State) (State, *Detection) {
	if observation.Position.Speed <= rule.SpeedLimit {
		return State{}, nil
	}
	state.Streak++
	if state.Streak < confirmations || state.Active {
		return state, nil
	}
	state.Active = true
	return state, &Detection{Data: map[string]string{
		"speed": formatNumber(observation.Position.Speed),
		"limit": formatNumber(rule.SpeedLimit),
	}}
}

// GeofenceEvaluator detecta la transición de entrada o de salida de una geocerca.
type GeofenceEvaluator struct {
	code    string
	onEnter bool
}

func NewGeofenceEnterEvaluator() GeofenceEvaluator {
	return GeofenceEvaluator{code: entities.NotificationGeofenceEnter, onEnter: true}
}

func NewGeofenceExitEvaluator() GeofenceEvaluator {
	return GeofenceEvaluator{code: entities.NotificationGeofenceExit}
}

func (e GeofenceEvaluator) Code() string    { return e.code }
func (e GeofenceEvaluator) NeedsZone() bool { return true }

func (e GeofenceEvaluator) Evaluate(rule Rule, observation Observation, state State) (State, *Detection) {
	if observation.Inside == nil {
		return state, nil
	}
	inside := *observation.Inside

	if state.Version != rule.GeofenceVersion || state.Inside == nil {
		// Primera lectura o geocerca editada: solo se fija la referencia, sin disparar.
		return State{Inside: &inside, Version: rule.GeofenceVersion}, nil
	}
	if *state.Inside == inside {
		state.Streak = 0
		return state, nil
	}

	state.Streak++
	if state.Streak < confirmations {
		return state, nil
	}
	state.Inside = &inside
	state.Streak = 0
	if inside != e.onEnter {
		return state, nil
	}
	return state, &Detection{Data: map[string]string{"geofence": rule.GeofenceName}}
}

// ScheduleEvaluator dispara una vez por periodo fuera de horario si el vehículo se mueve.
type ScheduleEvaluator struct{}

func (ScheduleEvaluator) Code() string    { return entities.NotificationOutOfSchedule }
func (ScheduleEvaluator) NeedsZone() bool { return false }

func (ScheduleEvaluator) Evaluate(rule Rule, observation Observation, state State) (State, *Detection) {
	if rule.Window.Allows(observation.Local) {
		return State{}, nil
	}
	if observation.Position.Speed < scheduleMovingSpeedKmh {
		state.Streak = 0
		return state, nil
	}
	state.Streak++
	if state.Streak < confirmations || state.Active {
		return state, nil
	}
	state.Active = true
	return state, &Detection{Data: map[string]string{
		"speed":  formatNumber(observation.Position.Speed),
		"window": windowLabel(rule.Window),
	}}
}

func windowLabel(window Window) string {
	if !window.HasTime {
		return "días permitidos"
	}
	return clockLabel(window.StartMinute) + " a " + clockLabel(window.EndMinute)
}

func clockLabel(minutes int) string {
	hours, rest := minutes/60, minutes%60
	return twoDigits(hours) + ":" + twoDigits(rest)
}

func twoDigits(value int) string {
	if value < 10 {
		return "0" + strconv.Itoa(value)
	}
	return strconv.Itoa(value)
}

// DefaultEvaluators es el registro de tipos soportados; agregar un tipo es sumar un evaluador aquí.
func DefaultEvaluators() map[string]Evaluator {
	evaluators := []Evaluator{
		SpeedEvaluator{},
		NewGeofenceEnterEvaluator(),
		NewGeofenceExitEvaluator(),
		ScheduleEvaluator{},
	}
	registry := make(map[string]Evaluator, len(evaluators))
	for _, evaluator := range evaluators {
		registry[evaluator.Code()] = evaluator
	}
	return registry
}
