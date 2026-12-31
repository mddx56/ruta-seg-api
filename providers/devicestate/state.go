package devicestate

import (
	"os"
	"strconv"
	"time"
)

const (
	CategoryLive    = "live"
	CategoryIdling  = "idling"
	CategoryParked  = "parked"
	CategoryOffline = "offline"

	MovementNoPosition = "no_position"

	GPSFix           = "fix"
	GPSNoFix         = "no_fix"
	GPSClockAdjusted = "clock_adjusted"
	GPSUnknown       = "unknown"

	movingSpeedKmh = 5
)

// Config define cuándo un equipo deja de considerarse conectado y cuándo su última ubicación deja de ser reciente.
type Config struct {
	OfflineAfter        time.Duration
	FreshPositionWithin time.Duration
}

func LoadConfig() Config {
	return Config{
		OfflineAfter:        durationFromEnv("DEVICE_OFFLINE_AFTER_SECONDS", 400),
		FreshPositionWithin: durationFromEnv("DEVICE_POSITION_FRESH_SECONDS", 60),
	}
}

func durationFromEnv(key string, fallbackSeconds int) time.Duration {
	if seconds, err := strconv.Atoi(os.Getenv(key)); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return time.Duration(fallbackSeconds) * time.Second
}

type Input struct {
	Now                time.Time
	LastSeen           time.Time
	PositionServerTime time.Time
	Speed              int
	Ignition           *bool
	GPSFixed           *bool
	ClockAdjusted      bool
}

type Result struct {
	Online   bool
	Category string
	Movement string
	GPS      string
	LastSeen time.Time
}

// Compute es la única regla de estado del sistema: usa solo el reloj del servidor y cualquier
// trama recibida cuenta como señal de vida.
func (c Config) Compute(in Input) Result {
	lastSeen := in.LastSeen
	if lastSeen.IsZero() || in.PositionServerTime.After(lastSeen) {
		lastSeen = in.PositionServerTime
	}

	result := Result{LastSeen: lastSeen, GPS: GPSState(in.GPSFixed, in.ClockAdjusted)}
	result.Online = !lastSeen.IsZero() && in.Now.Sub(lastSeen) <= c.OfflineAfter

	atRest := CategoryParked
	if in.Ignition != nil && *in.Ignition {
		atRest = CategoryIdling
	}

	switch {
	case in.PositionServerTime.IsZero() || in.Now.Sub(in.PositionServerTime) > c.FreshPositionWithin:
		result.Movement = MovementNoPosition
	case in.Speed > movingSpeedKmh:
		result.Movement = CategoryLive
	default:
		result.Movement = atRest
	}

	switch {
	case !result.Online:
		result.Category = CategoryOffline
	case result.Movement == MovementNoPosition:
		result.Category = atRest
	default:
		result.Category = result.Movement
	}
	return result
}

func GPSState(fixed *bool, clockAdjusted bool) string {
	switch {
	case clockAdjusted:
		return GPSClockAdjusted
	case fixed == nil:
		return GPSUnknown
	case *fixed:
		return GPSFix
	default:
		return GPSNoFix
	}
}
