package alarmengine

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/google/uuid"
)

type fakeRules struct {
	rules []Rule
	err   error
}

func (f fakeRules) ForTenant(context.Context, uuid.UUID) ([]Rule, error) { return f.rules, f.err }

type fakeZones struct {
	inside map[uuid.UUID]bool
	err    error
	calls  int
}

func (f *fakeZones) Contains(_ context.Context, ids []uuid.UUID, _, _ float64) (map[uuid.UUID]bool, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	result := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		result[id] = f.inside[id]
	}
	return result, nil
}

type collectingSink struct {
	mutex  sync.Mutex
	events []Event
}

func (c *collectingSink) Emit(_ context.Context, event Event) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.events = append(c.events, event)
}

type panickingEvaluator struct{}

func (panickingEvaluator) Code() string    { return "BOOM" }
func (panickingEvaluator) NeedsZone() bool { return false }
func (panickingEvaluator) Evaluate(Rule, Observation, State) (State, *Detection) {
	panic("evaluador roto")
}

func newTestEngine(rules []Rule, zones ZoneChecker, sink EventSink, extra ...Evaluator) *Engine {
	evaluators := DefaultEvaluators()
	for _, evaluator := range extra {
		evaluators[evaluator.Code()] = evaluator
	}
	return New(Dependencies{
		Rules:      fakeRules{rules: rules},
		States:     NewMemoryStateStore(),
		Zones:      zones,
		Sink:       sink,
		Evaluators: evaluators,
		Workers:    1,
		QueueSize:  2,
	})
}

func speedRule(limit float64, imeis ...string) Rule {
	rule := Rule{ID: uuid.New(), Name: "Velocidad", Code: entities.NotificationSpeedExceeded, SpeedLimit: limit, IMEIs: map[string]struct{}{}}
	for _, imei := range imeis {
		rule.IMEIs[imei] = struct{}{}
	}
	return rule
}

func positionOf(imei string, speed float64) Position {
	return Position{IMEI: imei, Speed: speed, At: time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)}
}

func TestEngineEmitsOnConfirmedSpeedAndIgnoresOtherDevices(t *testing.T) {
	sink := &collectingSink{}
	engine := newTestEngine([]Rule{speedRule(60, "AAA")}, &fakeZones{}, sink)

	for index := 0; index < confirmations; index++ {
		engine.Process(context.Background(), positionOf("BBB", 120))
	}
	if len(sink.events) != 0 {
		t.Fatal("un dispositivo fuera de la regla no debe generar eventos")
	}

	for index := 0; index < confirmations; index++ {
		engine.Process(context.Background(), positionOf("AAA", 120))
	}
	if len(sink.events) != 1 || sink.events[0].Rule.Code != entities.NotificationSpeedExceeded {
		t.Fatalf("se esperaba un evento de velocidad, llegaron %d", len(sink.events))
	}
}

func TestEngineSkipsRulesOutsideTheirWindow(t *testing.T) {
	sink := &collectingSink{}
	start, end := "08:00:00", "09:00:00"
	rule := speedRule(60)
	rule.Window = newWindow(&start, &end, 127)
	engine := newTestEngine([]Rule{rule}, &fakeZones{}, sink)

	for index := 0; index < confirmations; index++ {
		engine.Process(context.Background(), positionOf("AAA", 120))
	}
	if len(sink.events) != 0 {
		t.Fatal("fuera de su ventana la regla no se evalúa")
	}
}

func TestEngineQueriesZonesOncePerPositionAndSurvivesZoneErrors(t *testing.T) {
	zoneID := uuid.New()
	rules := []Rule{
		{ID: uuid.New(), Code: entities.NotificationGeofenceEnter, GeofenceID: zoneID, GeofenceVersion: 1},
		{ID: uuid.New(), Code: entities.NotificationGeofenceExit, GeofenceID: zoneID, GeofenceVersion: 1},
	}

	zones := &fakeZones{inside: map[uuid.UUID]bool{zoneID: true}}
	engine := newTestEngine(rules, zones, &collectingSink{})
	engine.Process(context.Background(), positionOf("AAA", 0))
	if zones.calls != 1 {
		t.Fatalf("dos reglas sobre la misma geocerca deben consultar PostGIS una vez, fueron %d", zones.calls)
	}

	failing := &fakeZones{err: errors.New("postgis caído")}
	engine = newTestEngine(rules, failing, &collectingSink{})
	engine.Process(context.Background(), positionOf("AAA", 0))
}

func TestEngineIsolatesFailingEvaluators(t *testing.T) {
	sink := &collectingSink{}
	broken := Rule{ID: uuid.New(), Code: "BOOM"}
	engine := newTestEngine([]Rule{broken, speedRule(60)}, &fakeZones{}, sink, panickingEvaluator{})

	for index := 0; index < confirmations; index++ {
		engine.Process(context.Background(), positionOf("AAA", 120))
	}
	if len(sink.events) != 1 {
		t.Fatal("una regla que falla no debe impedir que las demás se evalúen")
	}
}

func TestEngineIgnoresRulesWithoutEvaluator(t *testing.T) {
	sink := &collectingSink{}
	engine := newTestEngine([]Rule{{ID: uuid.New(), Code: "DESCONOCIDO"}}, &fakeZones{}, sink)
	engine.Process(context.Background(), positionOf("AAA", 100))
	if len(sink.events) != 0 {
		t.Fatal("un tipo sin evaluador se ignora")
	}
}

func TestSubmitNeverBlocksAndCountsDrops(t *testing.T) {
	engine := newTestEngine(nil, &fakeZones{}, &collectingSink{})

	done := make(chan struct{})
	go func() {
		for index := 0; index < 50; index++ {
			engine.Submit(positionOf("AAA", 10))
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Submit se bloqueó con la cola llena")
	}
	if engine.dropped.Load() == 0 {
		t.Fatal("con la cola llena se esperaban descartes")
	}
}

func TestEngineWorkersProcessSubmittedPositions(t *testing.T) {
	sink := &collectingSink{}
	engine := newTestEngine([]Rule{speedRule(60)}, &fakeZones{}, sink)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	engine.Start(ctx)

	engine.Submit(positionOf("AAA", 120))
	engine.Submit(positionOf("AAA", 120))

	deadline := time.After(2 * time.Second)
	for {
		sink.mutex.Lock()
		count := len(sink.events)
		sink.mutex.Unlock()
		if count == 1 {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("el worker no procesó las posiciones, eventos: %d", count)
		case <-time.After(10 * time.Millisecond):
		}
	}
}
