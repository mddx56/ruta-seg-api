package service

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

const summaryKey = "summary"

type AuditService interface {
	List(ctx context.Context, filter dto.AuditFilter) (dto.AuditPage, error)
}

type auditService struct {
	base
}

func NewAuditService(injector *do.Injector) (AuditService, error) {
	return &auditService{base{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}}, nil
}

// recordAudit se escribe en la misma transacción que el cambio: o quedan los dos o ninguno.
func recordAudit(tx *gorm.DB, actor dto.Actor, tenantID *uuid.UUID, entity entities.IamAuditEntity, entityID, summary string, before, after map[string]any) error {
	if after == nil {
		after = map[string]any{}
	}
	after[summaryKey] = summary
	return tx.Create(&entities.IamAuditLog{
		TenantID:         tenantID,
		ActorUserID:      actor.UserID,
		ActingAsPlatform: actor.IsPlatform,
		Entity:           entity,
		EntityID:         entityID,
		Change:           entities.IamAuditChange{Before: before, After: after},
	}).Error
}

func (s *auditService) List(ctx context.Context, filter dto.AuditFilter) (dto.AuditPage, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 {
		filter.Limit = dto.DefaultAuditLimit
	}
	if filter.Limit > dto.MaxAuditLimit {
		filter.Limit = dto.MaxAuditLimit
	}

	query := s.platformDB(ctx).Model(&entities.IamAuditLog{})
	if filter.TenantID != nil {
		query = query.Where("tenant_id = ?", *filter.TenantID)
	}
	if filter.Entity != "" {
		query = query.Where("entity = ?", filter.Entity)
	}
	if filter.ActorID != nil {
		query = query.Where("actor_user_id = ?", *filter.ActorID)
	}
	if filter.From != nil {
		query = query.Where("created_at >= ?", *filter.From)
	}
	if filter.To != nil {
		query = query.Where("created_at <= ?", *filter.To)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return dto.AuditPage{}, err
	}
	var rows []entities.IamAuditLog
	if err := query.Order("created_at DESC").Limit(filter.Limit).Offset((filter.Page - 1) * filter.Limit).Find(&rows).Error; err != nil {
		return dto.AuditPage{}, err
	}

	actorIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		actorIDs = append(actorIDs, row.ActorUserID)
	}
	names := map[uuid.UUID]string{}
	if len(actorIDs) > 0 {
		var users []struct {
			ID   uuid.UUID
			Name string
		}
		if err := s.platformDB(ctx).Table("users").Select("id, name").Where("id IN ?", actorIDs).Scan(&users).Error; err != nil {
			return dto.AuditPage{}, err
		}
		for _, user := range users {
			names[user.ID] = user.Name
		}
	}

	items := make([]dto.AuditEntry, 0, len(rows))
	for _, row := range rows {
		summary, _ := row.Change.After[summaryKey].(string)
		items = append(items, dto.AuditEntry{
			ID: row.ID, TenantID: row.TenantID, ActorUserID: row.ActorUserID, ActorName: names[row.ActorUserID],
			ActingAsPlatform: row.ActingAsPlatform, Entity: row.Entity, EntityID: row.EntityID,
			Summary: summary, Change: row.Change, CreatedAt: row.CreatedAt,
		})
	}
	return dto.AuditPage{Items: items, Total: total, Page: filter.Page, Limit: filter.Limit}, nil
}
