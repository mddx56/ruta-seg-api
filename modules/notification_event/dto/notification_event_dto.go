package dto

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	DefaultPerPage = 20
	MaxPerPage     = 100

	MESSAGE_SUCCESS  = "Éxito"
	MESSAGE_RESOLVED = "Evento resuelto"
)

var ErrEventNotFound = errors.New("evento no encontrado")

type EventFilter struct {
	Page     int
	PerPage  int
	IMEI     string
	TypeCode string
	Resolved *bool
	From     *time.Time
	To       *time.Time
}

type EventItem struct {
	ID         uuid.UUID       `json:"id"`
	TypeCode   string          `json:"type_code"`
	TypeName   string          `json:"type_name"`
	Level      string          `json:"level"`
	RuleID     *uuid.UUID      `json:"rule_id,omitempty"`
	RuleName   *string         `json:"rule_name,omitempty"`
	IMEI       string          `json:"imei"`
	VehicleID  *uuid.UUID      `json:"vehicle_id,omitempty"`
	Placa      *string         `json:"placa,omitempty"`
	Latitude   float64         `json:"latitude"`
	Longitude  float64         `json:"longitude"`
	Speed      float64         `json:"speed"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data,omitempty"`
	Notified   bool            `json:"notified"`
	IsResolved bool            `json:"is_resolved"`
	ResolvedAt *time.Time      `json:"resolved_at,omitempty"`
	Notes      string          `json:"notes,omitempty"`
}

type EventPage struct {
	Items   []EventItem `json:"items"`
	Total   int64       `json:"total"`
	Page    int         `json:"page"`
	PerPage int         `json:"per_page"`
}

type ResolveRequest struct {
	Notes string `json:"notes" binding:"max=500"`
}
