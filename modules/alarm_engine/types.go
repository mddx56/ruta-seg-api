package alarmengine

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Position es lo que el motor necesita de cada posición recibida.
type Position struct {
	IMEI      string
	TenantID  uuid.UUID
	VehicleID uuid.UUID
	UserID    uuid.UUID
	Latitude  float64
	Longitude float64
	Speed     float64
	At        time.Time
}

// Rule es la foto inmutable de una regla activa, lista para evaluar.
type Rule struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	Name            string
	Code            string
	IMEIs           map[string]struct{}
	SpeedLimit      float64
	GeofenceID      uuid.UUID
	GeofenceName    string
	GeofenceVersion int
	Window          Window
}

// AppliesTo: sin dispositivos explícitos la regla vale para todos los del tenant.
func (r Rule) AppliesTo(imei string) bool {
	if len(r.IMEIs) == 0 {
		return true
	}
	_, ok := r.IMEIs[imei]
	return ok
}

// State es la memoria de una regla para un dispositivo; vive en Redis entre posiciones.
type State struct {
	Streak  int   `json:"streak"`
	Active  bool  `json:"active"`
	Inside  *bool `json:"inside,omitempty"`
	Version int   `json:"version,omitempty"`
}

func (s State) equal(other State) bool {
	if s.Streak != other.Streak || s.Active != other.Active || s.Version != other.Version {
		return false
	}
	if (s.Inside == nil) != (other.Inside == nil) {
		return false
	}
	return s.Inside == nil || *s.Inside == *other.Inside
}

// Observation es la posición ya enriquecida con lo que el evaluador no puede calcular solo.
type Observation struct {
	Position Position
	// Inside es el resultado de PostGIS para la geocerca de la regla; nil si no se pudo determinar.
	Inside *bool
	// Local es la hora de la posición en la zona horaria operativa.
	Local time.Time
}

// Detection indica que la regla se cumplió; Data viaja al evento y a la notificación.
type Detection struct {
	Data map[string]string
}

// Evaluator decide, sin tocar infraestructura, si una posición dispara una regla.
type Evaluator interface {
	Code() string
	NeedsZone() bool
	Evaluate(rule Rule, observation Observation, state State) (State, *Detection)
}

type RuleSource interface {
	ForTenant(ctx context.Context, tenantID uuid.UUID) ([]Rule, error)
}

type RuleInvalidator interface {
	Invalidate(tenantID uuid.UUID)
}

type StateStore interface {
	Load(ctx context.Context, ruleID uuid.UUID, imei string) State
	Save(ctx context.Context, ruleID uuid.UUID, imei string, state State)
}

type ZoneChecker interface {
	Contains(ctx context.Context, geofenceIDs []uuid.UUID, latitude, longitude float64) (map[uuid.UUID]bool, error)
}

// Event es un disparo confirmado.
type Event struct {
	Rule      Rule
	Position  Position
	Detection Detection
}

type EventSink interface {
	Emit(ctx context.Context, event Event)
}
