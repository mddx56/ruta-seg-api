package alarmengine

import (
	"context"
	"hash/fnv"
	"log"
	"sync/atomic"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
)

const (
	operationalZone  = "America/La_Paz"
	defaultWorkers   = 2
	defaultQueueSize = 512
	processTimeout   = 5 * time.Second
	dropLogEvery     = 100
)

// Engine evalúa cada posición contra las reglas activas del tenant, fuera del camino de recepción:
// las posiciones entran a colas acotadas (una por worker, particionadas por IMEI para conservar el orden)
// y, si una cola se llena, se descarta la evaluación en vez de frenar la ingesta.
type Engine struct {
	rules      RuleSource
	states     StateStore
	zones      ZoneChecker
	sink       EventSink
	evaluators map[string]Evaluator
	location   *time.Location

	queues  []chan Position
	dropped atomic.Int64
}

type Dependencies struct {
	Rules      RuleSource
	States     StateStore
	Zones      ZoneChecker
	Sink       EventSink
	Evaluators map[string]Evaluator
	Workers    int
	QueueSize  int
}

func New(deps Dependencies) *Engine {
	workers := deps.Workers
	if workers < 1 {
		workers = defaultWorkers
	}
	queueSize := deps.QueueSize
	if queueSize < 1 {
		queueSize = defaultQueueSize
	}
	evaluators := deps.Evaluators
	if evaluators == nil {
		evaluators = DefaultEvaluators()
	}
	location, err := time.LoadLocation(operationalZone)
	if err != nil {
		location = time.FixedZone(operationalZone, -4*60*60)
	}

	engine := &Engine{
		rules:      deps.Rules,
		states:     deps.States,
		zones:      deps.Zones,
		sink:       deps.Sink,
		evaluators: evaluators,
		location:   location,
		queues:     make([]chan Position, workers),
	}
	for index := range engine.queues {
		engine.queues[index] = make(chan Position, queueSize)
	}
	return engine
}

// Start lanza los workers; terminan al cancelarse ctx.
func (e *Engine) Start(ctx context.Context) {
	for _, queue := range e.queues {
		go e.work(ctx, queue)
	}
}

// Submit no bloquea nunca: si la cola está llena, descarta y lo cuenta.
func (e *Engine) Submit(position Position) {
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(position.IMEI))
	queue := e.queues[int(hasher.Sum32())%len(e.queues)]

	select {
	case queue <- position:
	default:
		if total := e.dropped.Add(1); total%dropLogEvery == 1 {
			log.Printf("[alarm-engine] cola llena, evaluaciones descartadas: %d", total)
		}
	}
}

func (e *Engine) work(ctx context.Context, queue <-chan Position) {
	for {
		select {
		case <-ctx.Done():
			return
		case position := <-queue:
			e.safeProcess(ctx, position)
		}
	}
}

func (e *Engine) safeProcess(ctx context.Context, position Position) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("[alarm-engine] pánico evaluando %s: %v", position.IMEI, recovered)
		}
	}()

	callCtx, cancel := context.WithTimeout(tenant.WithTenant(ctx, position.TenantID), processTimeout)
	defer cancel()
	e.Process(callCtx, position)
}

// Process evalúa una posición de forma síncrona; es el punto que usan los workers y los tests.
func (e *Engine) Process(ctx context.Context, position Position) {
	rules, err := e.rules.ForTenant(ctx, position.TenantID)
	if err != nil {
		log.Printf("[alarm-engine] no se pudieron cargar las reglas del tenant %s: %v", position.TenantID, err)
		return
	}

	local := position.At.In(e.location)
	applicable := make([]Rule, 0, len(rules))
	zoneIDs := make([]uuid.UUID, 0)
	seenZones := make(map[uuid.UUID]struct{})
	for _, rule := range rules {
		evaluator, known := e.evaluators[rule.Code]
		if !known || !rule.AppliesTo(position.IMEI) {
			continue
		}
		if rule.Code != entities.NotificationOutOfSchedule && !rule.Window.Allows(local) {
			continue
		}
		applicable = append(applicable, rule)
		if _, seen := seenZones[rule.GeofenceID]; evaluator.NeedsZone() && !seen {
			seenZones[rule.GeofenceID] = struct{}{}
			zoneIDs = append(zoneIDs, rule.GeofenceID)
		}
	}
	if len(applicable) == 0 {
		return
	}

	var inside map[uuid.UUID]bool
	if len(zoneIDs) > 0 {
		inside, err = e.zones.Contains(ctx, zoneIDs, position.Latitude, position.Longitude)
		if err != nil {
			log.Printf("[alarm-engine] no se pudo evaluar geocercas para %s: %v", position.IMEI, err)
			inside = nil
		}
	}

	for _, rule := range applicable {
		observation := Observation{Position: position, Local: local}
		if value, found := inside[rule.GeofenceID]; found {
			observation.Inside = &value
		}
		e.evaluateRule(ctx, rule, observation)
	}
}

func (e *Engine) evaluateRule(ctx context.Context, rule Rule, observation Observation) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("[alarm-engine] pánico en la regla %s (%s): %v", rule.ID, rule.Code, recovered)
		}
	}()

	imei := observation.Position.IMEI
	previous := e.states.Load(ctx, rule.ID, imei)
	next, detection := e.evaluators[rule.Code].Evaluate(rule, observation, previous)
	if !next.equal(previous) {
		e.states.Save(ctx, rule.ID, imei, next)
	}
	if detection != nil {
		e.sink.Emit(ctx, Event{Rule: rule, Position: observation.Position, Detection: *detection})
	}
}
