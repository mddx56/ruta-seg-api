package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	alarmengine "github.com/Caknoooo/go-gin-clean-starter/modules/alarm_engine"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/repository"
	auditservice "github.com/Caknoooo/go-gin-clean-starter/modules/audit/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

type AlarmRuleService interface {
	Create(ctx context.Context, req dto.AlarmRuleRequest, who actor.Actor) (dto.AlarmRuleResponse, error)
	Update(ctx context.Context, id uuid.UUID, req dto.AlarmRuleRequest, who actor.Actor) (dto.AlarmRuleResponse, error)
	Delete(ctx context.Context, id uuid.UUID, who actor.Actor) error
	ToggleActive(ctx context.Context, id uuid.UUID, who actor.Actor) (dto.AlarmRuleResponse, error)
	FindAll(ctx context.Context, who actor.Actor) ([]dto.AlarmRuleResponse, error)
	FindByID(ctx context.Context, id uuid.UUID, who actor.Actor) (dto.AlarmRuleResponse, error)
	ListRuleTypes(ctx context.Context) ([]dto.RuleTypeResponse, error)
}

type alarmRuleService struct {
	repo     repository.AlarmRuleRepository
	injector *do.Injector
}

func NewAlarmRuleService(repo repository.AlarmRuleRepository, injector *do.Injector) AlarmRuleService {
	return &alarmRuleService{repo: repo, injector: injector}
}

func (s *alarmRuleService) Create(ctx context.Context, req dto.AlarmRuleRequest, who actor.Actor) (dto.AlarmRuleResponse, error) {
	rule, imeis, err := s.build(ctx, req, who)
	if err != nil {
		return dto.AlarmRuleResponse{}, err
	}
	rule.CreatedByID = who.UserID
	for _, imei := range imeis {
		rule.Devices = append(rule.Devices, entities.Device{IMEI: imei})
	}

	if err := s.repo.Create(ctx, &rule); err != nil {
		return dto.AlarmRuleResponse{}, err
	}
	s.afterChange(ctx, who, rule.ID, entities.AuditActionCreate, nil, snapshot(rule, imeis))

	created, err := s.repo.FindByID(ctx, rule.ID, nil)
	if err != nil {
		return dto.AlarmRuleResponse{}, err
	}
	return toResponse(created), nil
}

func (s *alarmRuleService) Update(ctx context.Context, id uuid.UUID, req dto.AlarmRuleRequest, who actor.Actor) (dto.AlarmRuleResponse, error) {
	current, err := s.find(ctx, id, who)
	if err != nil {
		return dto.AlarmRuleResponse{}, err
	}

	rule, imeis, err := s.build(ctx, req, who)
	if err != nil {
		return dto.AlarmRuleResponse{}, err
	}
	rule.ID = id
	if req.IsActive == nil {
		rule.IsActive = current.IsActive
	}
	if err := s.repo.Update(ctx, &rule, imeis); err != nil {
		return dto.AlarmRuleResponse{}, translateNotFound(err)
	}
	s.afterChange(ctx, who, id, entities.AuditActionUpdate, snapshot(current, deviceIMEIs(current)), snapshot(rule, imeis))

	updated, err := s.repo.FindByID(ctx, id, nil)
	if err != nil {
		return dto.AlarmRuleResponse{}, err
	}
	return toResponse(updated), nil
}

func (s *alarmRuleService) Delete(ctx context.Context, id uuid.UUID, who actor.Actor) error {
	current, err := s.find(ctx, id, who)
	if err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return translateNotFound(err)
	}
	s.afterChange(ctx, who, id, entities.AuditActionDelete, snapshot(current, deviceIMEIs(current)), nil)
	return nil
}

func (s *alarmRuleService) ToggleActive(ctx context.Context, id uuid.UUID, who actor.Actor) (dto.AlarmRuleResponse, error) {
	current, err := s.find(ctx, id, who)
	if err != nil {
		return dto.AlarmRuleResponse{}, err
	}
	if err := s.repo.SetActive(ctx, id, !current.IsActive); err != nil {
		return dto.AlarmRuleResponse{}, translateNotFound(err)
	}
	s.afterChange(ctx, who, id, entities.AuditActionUpdate,
		map[string]any{"is_active": current.IsActive}, map[string]any{"is_active": !current.IsActive})

	updated, err := s.find(ctx, id, who)
	if err != nil {
		return dto.AlarmRuleResponse{}, err
	}
	return toResponse(updated), nil
}

func (s *alarmRuleService) FindAll(ctx context.Context, who actor.Actor) ([]dto.AlarmRuleResponse, error) {
	rules, err := s.repo.FindAll(ctx, who.OwnerScope())
	if err != nil {
		return nil, err
	}
	responses := make([]dto.AlarmRuleResponse, 0, len(rules))
	for _, rule := range rules {
		responses = append(responses, toResponse(rule))
	}
	return responses, nil
}

func (s *alarmRuleService) FindByID(ctx context.Context, id uuid.UUID, who actor.Actor) (dto.AlarmRuleResponse, error) {
	rule, err := s.find(ctx, id, who)
	if err != nil {
		return dto.AlarmRuleResponse{}, err
	}
	return toResponse(rule), nil
}

func (s *alarmRuleService) ListRuleTypes(ctx context.Context) ([]dto.RuleTypeResponse, error) {
	types, err := s.repo.ListRuleTypes(ctx)
	if err != nil {
		return nil, err
	}
	responses := make([]dto.RuleTypeResponse, 0, len(types))
	for _, notificationType := range types {
		responses = append(responses, dto.RuleTypeResponse{
			Code:        notificationType.Code,
			Name:        notificationType.Name,
			Description: notificationType.Description,
			Level:       notificationType.Level,
		})
	}
	return responses, nil
}

func (s *alarmRuleService) find(ctx context.Context, id uuid.UUID, who actor.Actor) (entities.AlarmRule, error) {
	rule, err := s.repo.FindByID(ctx, id, who.OwnerScope())
	return rule, translateNotFound(err)
}

func translateNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.ErrRuleNotFound
	}
	return err
}

// build valida la solicitud contra su tipo y contra lo que existe en el tenant, y arma la entidad.
func (s *alarmRuleService) build(ctx context.Context, req dto.AlarmRuleRequest, who actor.Actor) (entities.AlarmRule, []string, error) {
	if _, err := s.repo.FindRuleType(ctx, req.NotificationTypeCode); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entities.AlarmRule{}, nil, invalidRule("el tipo %q no existe o no admite reglas", req.NotificationTypeCode)
		}
		return entities.AlarmRule{}, nil, err
	}
	normalized, err := validateRule(req)
	if err != nil {
		return entities.AlarmRule{}, nil, err
	}

	imeis := uniqueIMEIs(req.DeviceIMEIs)
	if err := s.checkDevices(ctx, imeis, who); err != nil {
		return entities.AlarmRule{}, nil, err
	}
	if req.GeofenceID != nil {
		usable, err := s.repo.GeofenceUsable(ctx, *req.GeofenceID, who.OwnerScope())
		if err != nil {
			return entities.AlarmRule{}, nil, err
		}
		if !usable {
			return entities.AlarmRule{}, nil, invalidRule("la geocerca no existe, está pausada o no es tuya")
		}
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	return entities.AlarmRule{
		Name:                 req.Name,
		NotificationTypeCode: req.NotificationTypeCode,
		SpeedLimit:           req.SpeedLimit,
		GeofenceID:           req.GeofenceID,
		TimeStart:            normalized.timeStart,
		TimeEnd:              normalized.timeEnd,
		DaysOfWeek:           normalized.daysOfWeek,
		IsActive:             isActive,
	}, imeis, nil
}

// checkDevices: el admin puede dejar la lista vacía (toda la flota); el usuario debe elegir y solo entre sus vehículos.
func (s *alarmRuleService) checkDevices(ctx context.Context, imeis []string, who actor.Actor) error {
	owner := who.OwnerScope()
	if owner == nil {
		if len(imeis) == 0 {
			return nil
		}
		found, err := s.repo.CountDevices(ctx, imeis)
		if err != nil {
			return err
		}
		if found != int64(len(imeis)) {
			return invalidRule("uno o más dispositivos no existen")
		}
		return nil
	}

	if len(imeis) == 0 {
		return invalidRule("elige al menos uno de tus vehículos")
	}
	found, err := s.repo.CountOwnedDevices(ctx, imeis, *owner)
	if err != nil {
		return err
	}
	if found != int64(len(imeis)) {
		return invalidRule("uno o más vehículos no son tuyos")
	}
	return nil
}

func (s *alarmRuleService) afterChange(ctx context.Context, who actor.Actor, id uuid.UUID, action entities.AuditAction, before, after map[string]any) {
	if invalidator, err := do.Invoke[alarmengine.RuleInvalidator](s.injector); err == nil {
		if tenantID, ok := tenant.FromContext(ctx); ok {
			invalidator.Invalidate(uuid.UUID(tenantID))
		}
	}
	if audit, err := do.Invoke[auditservice.ChangeLogService](s.injector); err == nil {
		audit.Record(ctx, auditservice.Entry{Actor: who, Entity: auditservice.EntityAlarmRule, EntityID: id, Action: action, Before: before, After: after})
	}
}

func uniqueIMEIs(imeis []string) []string {
	seen := make(map[string]struct{}, len(imeis))
	unique := make([]string, 0, len(imeis))
	for _, imei := range imeis {
		if imei == "" {
			continue
		}
		if _, duplicated := seen[imei]; duplicated {
			continue
		}
		seen[imei] = struct{}{}
		unique = append(unique, imei)
	}
	return unique
}

func deviceIMEIs(rule entities.AlarmRule) []string {
	imeis := make([]string, 0, len(rule.Devices))
	for _, device := range rule.Devices {
		imeis = append(imeis, device.IMEI)
	}
	return imeis
}

func snapshot(rule entities.AlarmRule, imeis []string) map[string]any {
	return map[string]any{
		"name":        rule.Name,
		"type":        rule.NotificationTypeCode,
		"speed_limit": rule.SpeedLimit,
		"geofence_id": rule.GeofenceID,
		"time_start":  rule.TimeStart,
		"time_end":    rule.TimeEnd,
		"days":        rule.DaysOfWeek,
		"is_active":   rule.IsActive,
		"devices":     fmt.Sprintf("%d", len(imeis)),
	}
}

func toResponse(rule entities.AlarmRule) dto.AlarmRuleResponse {
	response := dto.AlarmRuleResponse{
		ID:                   rule.ID,
		Name:                 rule.Name,
		NotificationTypeCode: rule.NotificationTypeCode,
		DeviceIMEIs:          deviceIMEIs(rule),
		SpeedLimit:           rule.SpeedLimit,
		GeofenceID:           rule.GeofenceID,
		TimeStart:            ClockLabel(rule.TimeStart),
		TimeEnd:              ClockLabel(rule.TimeEnd),
		DaysOfWeek:           rule.DaysOfWeek,
		IsActive:             rule.IsActive,
		CreatedByID:          rule.CreatedByID,
		CreatedAt:            rule.CreatedAt,
	}
	if rule.Geofence != nil {
		name := rule.Geofence.Name
		response.GeofenceName = &name
	}
	return response
}
