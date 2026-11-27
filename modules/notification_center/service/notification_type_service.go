package service

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/repository"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

var codePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// NotificationTypeService administra el catálogo global de tipos (solo super_admin).
type NotificationTypeService interface {
	FindAll(ctx context.Context, includeInactive bool) ([]dto.NotificationTypeResponse, error)
	Create(ctx context.Context, req dto.NotificationTypeCreateRequest) (dto.NotificationTypeResponse, error)
	Update(ctx context.Context, id uuid.UUID, req dto.NotificationTypeUpdateRequest) (dto.NotificationTypeResponse, error)
	ChangeStatus(ctx context.Context, id uuid.UUID) (dto.NotificationTypeResponse, error)
}

type notificationTypeService struct {
	repo repository.NotificationTypeRepository
}

func NewNotificationTypeService(injector *do.Injector) (NotificationTypeService, error) {
	return &notificationTypeService{repo: do.MustInvoke[repository.NotificationTypeRepository](injector)}, nil
}

func (s *notificationTypeService) FindAll(ctx context.Context, includeInactive bool) ([]dto.NotificationTypeResponse, error) {
	rows, err := s.repo.FindAll(ctx, !includeInactive)
	if err != nil {
		return nil, err
	}
	responses := make([]dto.NotificationTypeResponse, 0, len(rows))
	for _, row := range rows {
		responses = append(responses, toTypeResponse(row))
	}
	return responses, nil
}

func (s *notificationTypeService) Create(ctx context.Context, req dto.NotificationTypeCreateRequest) (dto.NotificationTypeResponse, error) {
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if !codePattern.MatchString(code) {
		return dto.NotificationTypeResponse{}, dto.ErrInvalidNotificationCode
	}
	if _, err := s.repo.FindByCode(ctx, code); err == nil {
		return dto.NotificationTypeResponse{}, dto.ErrDuplicateNotificationCode
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.NotificationTypeResponse{}, err
	}

	defaultEnabled := true
	if req.DefaultEnabled != nil {
		defaultEnabled = *req.DefaultEnabled
	}
	row := entities.NotificationType{
		Code:           code,
		Name:           strings.TrimSpace(req.Name),
		Description:    req.Description,
		Level:          req.Level,
		DefaultEnabled: defaultEnabled,
		Mandatory:      req.Mandatory,
	}
	row.Status = true
	if err := s.repo.Create(ctx, &row); err != nil {
		return dto.NotificationTypeResponse{}, err
	}
	return toTypeResponse(row), nil
}

func (s *notificationTypeService) Update(ctx context.Context, id uuid.UUID, req dto.NotificationTypeUpdateRequest) (dto.NotificationTypeResponse, error) {
	row, err := s.find(ctx, id)
	if err != nil {
		return dto.NotificationTypeResponse{}, err
	}
	if req.Name != nil {
		row.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		row.Description = req.Description
	}
	if req.Level != nil {
		row.Level = *req.Level
	}
	if req.DefaultEnabled != nil {
		row.DefaultEnabled = *req.DefaultEnabled
	}
	if req.Mandatory != nil {
		row.Mandatory = *req.Mandatory
	}
	if err := s.repo.Save(ctx, &row); err != nil {
		return dto.NotificationTypeResponse{}, err
	}
	return toTypeResponse(row), nil
}

func (s *notificationTypeService) ChangeStatus(ctx context.Context, id uuid.UUID) (dto.NotificationTypeResponse, error) {
	row, err := s.find(ctx, id)
	if err != nil {
		return dto.NotificationTypeResponse{}, err
	}
	row.Status = !row.Status
	if err := s.repo.Save(ctx, &row); err != nil {
		return dto.NotificationTypeResponse{}, err
	}
	return toTypeResponse(row), nil
}

func (s *notificationTypeService) find(ctx context.Context, id uuid.UUID) (entities.NotificationType, error) {
	row, err := s.repo.FindByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, dto.ErrNotificationTypeNotFound
	}
	return row, err
}

func toTypeResponse(row entities.NotificationType) dto.NotificationTypeResponse {
	return dto.NotificationTypeResponse{
		ID:             row.ID,
		Code:           row.Code,
		Name:           row.Name,
		Description:    row.Description,
		Level:          row.Level,
		DefaultEnabled: row.DefaultEnabled,
		Mandatory:      row.Mandatory,
		Status:         row.Status,
	}
}
