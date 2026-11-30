package alarmengine

import (
	"context"
	"log"
	"os"
	"strings"

	notificationservice "github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/samber/do"
	"gorm.io/gorm"
)

// Mode controla cuánto hace el motor: off no evalúa, shadow evalúa y guarda eventos sin notificar,
// on además notifica al dueño. Se elige con ALARM_ENGINE_MODE y por defecto está apagado.
type Mode string

const (
	ModeOff    Mode = "off"
	ModeShadow Mode = "shadow"
	ModeOn     Mode = "on"

	modeEnvironmentVariable = "ALARM_ENGINE_MODE"
)

func ModeFromEnvironment() Mode {
	switch Mode(strings.ToLower(strings.TrimSpace(os.Getenv(modeEnvironmentVariable)))) {
	case ModeOn:
		return ModeOn
	case ModeShadow:
		return ModeShadow
	default:
		return ModeOff
	}
}

// Register arma el motor y lo deja en el injector. La fuente de reglas se registra siempre, para que
// el módulo de reglas pueda invalidar su caché; el motor solo existe si el modo no es off.
func Register(injector *do.Injector) *Engine {
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	source := NewGormRuleSource(db)
	do.ProvideValue[RuleInvalidator](injector, source)

	mode := ModeFromEnvironment()
	if mode == ModeOff {
		log.Printf("[alarm-engine] apagado (%s=off)", modeEnvironmentVariable)
		return nil
	}

	var states StateStore = NewMemoryStateStore()
	if redisService, err := do.InvokeNamed[redisProvider.RedisService](injector, "Redis"); err == nil {
		states = NewRedisStateStore(redisService)
	} else {
		log.Printf("[alarm-engine] sin Redis: el estado de las reglas vive solo en memoria")
	}

	notifier, _ := do.Invoke[notificationservice.NotificationCenterService](injector)
	engine := New(Dependencies{
		Rules:  source,
		States: states,
		Zones:  NewPostGISZones(db),
		Sink:   NewEventRecorder(db, notifier, mode == ModeOn),
	})
	engine.Start(context.Background())
	do.ProvideValue(injector, engine)
	log.Printf("[alarm-engine] activo en modo %s", mode)
	return engine
}
