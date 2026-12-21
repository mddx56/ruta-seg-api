package service

import (
	"context"
	"fmt"
	"log"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

const (
	EntityVehicle      = "vehicle"
	EntityInstallation = "installation"
	EntityGeofence     = "geofence"
	EntityAlarmRule    = "alarm_rule"

	DefaultHistoryLimit = 100
)

// Entry describe un cambio a registrar. Before y After solo llevan los campos que importan.
type Entry struct {
	Actor    actor.Actor
	Entity   string
	EntityID uuid.UUID
	Action   entities.AuditAction
	Before   map[string]any
	After    map[string]any
}

type ChangeLogService interface {
	Record(ctx context.Context, entry Entry)
	// RecordTx guarda el registro dentro de la transacción de quien llama y devuelve el error: si falla, esa operación debe revertirse.
	RecordTx(ctx context.Context, tx *gorm.DB, entry Entry) error
	History(ctx context.Context, entity string, entityID uuid.UUID, limit int) ([]entities.AuditLog, error)
	// LatestByEntities devuelve, por cada id, el registro más reciente de esa acción.
	LatestByEntities(ctx context.Context, entity string, entityIDs []string, action entities.AuditAction) (map[string]entities.AuditLog, error)
}

type auditService struct {
	db *gorm.DB
}

func NewChangeLogService(injector *do.Injector) (ChangeLogService, error) {
	return &auditService{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}, nil
}

func (s *auditService) newRecord(ctx context.Context, entry Entry) entities.AuditLog {
	record := entities.AuditLog{
		ActorID:   entry.Actor.ID(),
		ActorRole: entry.Actor.Role,
		Entity:    entry.Entity,
		EntityID:  entry.EntityID.String(),
		Action:    entry.Action,
		Change:    entities.AuditChange{Before: entry.Before, After: entry.After},
		IP:        entry.Actor.IP,
	}
	if tenantID, ok := tenant.FromContext(ctx); ok {
		id := uuid.UUID(tenantID)
		record.TenantID = &id
	}
	return record
}

// Record nunca falla hacia quien llama: un problema de auditoría no debe tumbar la operación, pero se loguea.
func (s *auditService) Record(ctx context.Context, entry Entry) {
	record := s.newRecord(ctx, entry)
	if err := s.db.WithContext(ctx).Create(&record).Error; err != nil {
		log.Printf("[audit] no se pudo registrar %s %s de %s: %v", entry.Action, entry.EntityID, entry.Entity, err)
	}
}

func (s *auditService) RecordTx(ctx context.Context, tx *gorm.DB, entry Entry) error {
	record := s.newRecord(ctx, entry)
	if err := tx.Create(&record).Error; err != nil {
		return fmt.Errorf("auditoría de %s %s de %s: %w", entry.Action, entry.EntityID, entry.Entity, err)
	}
	return nil
}

func (s *auditService) History(ctx context.Context, entity string, entityID uuid.UUID, limit int) ([]entities.AuditLog, error) {
	if limit < 1 || limit > DefaultHistoryLimit {
		limit = DefaultHistoryLimit
	}
	query := s.db.WithContext(ctx).Where("entity = ? AND entity_id = ?", entity, entityID.String())
	if tenantID, ok := tenant.FromContext(ctx); ok {
		query = query.Where("tenant_id = ?", uuid.UUID(tenantID))
	}
	var logs []entities.AuditLog
	err := query.Order("created_at DESC").Limit(limit).Find(&logs).Error
	return logs, err
}

func (s *auditService) LatestByEntities(ctx context.Context, entity string, entityIDs []string, action entities.AuditAction) (map[string]entities.AuditLog, error) {
	latest := make(map[string]entities.AuditLog, len(entityIDs))
	if len(entityIDs) == 0 {
		return latest, nil
	}

	query := s.db.WithContext(ctx).Where("entity = ? AND action = ? AND entity_id IN ?", entity, action, entityIDs)
	if tenantID, ok := tenant.FromContext(ctx); ok {
		query = query.Where("tenant_id = ?", uuid.UUID(tenantID))
	}
	var logs []entities.AuditLog
	if err := query.Order("created_at ASC").Find(&logs).Error; err != nil {
		return nil, err
	}
	for _, log := range logs {
		latest[log.EntityID] = log
	}
	return latest, nil
}
