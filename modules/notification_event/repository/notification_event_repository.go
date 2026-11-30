package repository

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_event/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type EventRepository interface {
	Find(ctx context.Context, filter dto.EventFilter, owner *uuid.UUID) (dto.EventPage, error)
	Resolve(ctx context.Context, id, resolvedBy uuid.UUID, notes string, owner *uuid.UUID) error
}

type eventRepository struct {
	db *gorm.DB
}

func NewEventRepository(db *gorm.DB) EventRepository {
	return &eventRepository{db: db}
}

// ownedVehicleCondition limita los eventos a los vehículos del usuario.
const ownedVehicleCondition = "e.vehicle_id IN (SELECT id FROM vehicles WHERE user_id = ?)"

type eventRow struct {
	ID         uuid.UUID
	TypeCode   string
	TypeName   *string
	Level      *string
	RuleID     *uuid.UUID
	RuleName   *string
	IMEI       string `gorm:"column:imei"`
	VehicleID  *uuid.UUID
	Placa      *string
	Latitude   float64
	Longitude  float64
	Speed      float64
	OccurredAt time.Time
	Data       *string
	Notified   bool
	IsResolved bool
	ResolvedAt *time.Time
	Notes      string
}

func (row eventRow) toItem() dto.EventItem {
	item := dto.EventItem{
		ID:         row.ID,
		TypeCode:   row.TypeCode,
		TypeName:   row.TypeCode,
		RuleID:     row.RuleID,
		RuleName:   row.RuleName,
		IMEI:       row.IMEI,
		VehicleID:  row.VehicleID,
		Placa:      row.Placa,
		Latitude:   row.Latitude,
		Longitude:  row.Longitude,
		Speed:      row.Speed,
		OccurredAt: row.OccurredAt,
		Notified:   row.Notified,
		IsResolved: row.IsResolved,
		ResolvedAt: row.ResolvedAt,
		Notes:      row.Notes,
	}
	if row.TypeName != nil {
		item.TypeName = *row.TypeName
	}
	if row.Level != nil {
		item.Level = *row.Level
	}
	if row.Data != nil && json.Valid([]byte(*row.Data)) {
		item.Data = json.RawMessage(*row.Data)
	}
	return item
}

func (r *eventRepository) Find(ctx context.Context, filter dto.EventFilter, owner *uuid.UUID) (dto.EventPage, error) {
	tenantFilter, tenantArgs, err := tenant.SQLFilter(ctx, "e.tenant_id")
	if err != nil {
		return dto.EventPage{}, err
	}

	conditions := []string{"1 = 1"}
	args := append([]any{}, tenantArgs...)
	if owner != nil {
		conditions = append(conditions, ownedVehicleCondition)
		args = append(args, *owner)
	}
	if filter.IMEI != "" {
		conditions = append(conditions, "e.imei = ?")
		args = append(args, filter.IMEI)
	}
	if filter.TypeCode != "" {
		conditions = append(conditions, "e.type_code = ?")
		args = append(args, filter.TypeCode)
	}
	if filter.Resolved != nil {
		conditions = append(conditions, "e.is_resolved = ?")
		args = append(args, *filter.Resolved)
	}
	if filter.From != nil {
		conditions = append(conditions, "e.occurred_at >= ?")
		args = append(args, *filter.From)
	}
	if filter.To != nil {
		conditions = append(conditions, "e.occurred_at <= ?")
		args = append(args, *filter.To)
	}
	where := strings.Join(conditions, " AND ") + tenantFilter

	page := dto.EventPage{Items: []dto.EventItem{}, Page: filter.Page, PerPage: filter.PerPage}
	if err := r.db.WithContext(ctx).Raw("SELECT count(*) FROM notification_events e WHERE "+where, args...).Scan(&page.Total).Error; err != nil {
		return page, err
	}

	listArgs := append(append([]any{}, args...), filter.PerPage, (filter.Page-1)*filter.PerPage)
	var rows []eventRow
	err = r.db.WithContext(ctx).Raw(`SELECT e.id, e.type_code, t.name AS type_name, t.level AS level,
			e.rule_id, r.name AS rule_name, e.imei, e.vehicle_id, v.placa AS placa,
			e.latitude, e.longitude, e.speed, e.occurred_at, e.data::text AS data,
			e.notified, e.is_resolved, e.resolved_at, e.notes
		FROM notification_events e
		LEFT JOIN notification_types t ON t.code = e.type_code
		LEFT JOIN alarm_rules r ON r.id = e.rule_id
		LEFT JOIN vehicles v ON v.id = e.vehicle_id
		WHERE `+where+`
		ORDER BY e.occurred_at DESC
		LIMIT ? OFFSET ?`, listArgs...).Scan(&rows).Error
	if err != nil {
		return page, err
	}
	for _, row := range rows {
		page.Items = append(page.Items, row.toItem())
	}
	return page, nil
}

func (r *eventRepository) Resolve(ctx context.Context, id, resolvedBy uuid.UUID, notes string, owner *uuid.UUID) error {
	now := time.Now()
	query := r.db.WithContext(ctx).Model(&entities.NotificationEvent{}).Where("id = ?", id)
	if owner != nil {
		query = query.Where("vehicle_id IN (SELECT id FROM vehicles WHERE user_id = ?)", *owner)
	}
	result := query.Updates(map[string]any{"is_resolved": true, "resolved_at": now, "resolved_by": resolvedBy, "notes": notes})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return dto.ErrEventNotFound
	}
	return nil
}
