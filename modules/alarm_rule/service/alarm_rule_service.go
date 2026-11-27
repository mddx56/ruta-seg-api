package service

import (
	"context"
	"errors"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/alarm_rule/repository"
	"gorm.io/gorm"
)

type AlarmRuleService interface {
	Create(ctx context.Context, req dto.AlarmRuleCreateRequest) (dto.AlarmRuleResponse, error)
	FindAll(ctx context.Context) ([]dto.AlarmRuleResponse, error)
}

type alarmRuleService struct {
	alarmRuleRepository repository.AlarmRuleRepository
	db                  *gorm.DB
}

func NewAlarmRuleService(
	alarmRuleRepo repository.AlarmRuleRepository,
	db *gorm.DB,
) AlarmRuleService {
	return &alarmRuleService{
		alarmRuleRepository: alarmRuleRepo,
		db:                  db,
	}
}

func (s *alarmRuleService) Create(ctx context.Context, req dto.AlarmRuleCreateRequest) (dto.AlarmRuleResponse, error) {
	days := req.DaysOfWeek
	if days == 0 {
		days = 127 // Todos los días por defecto si no se especifica
	}

	var devices []entities.Device
	uniqueIMEIs := make(map[string]bool, len(req.DeviceIMEIs))
	for _, imei := range req.DeviceIMEIs {
		if uniqueIMEIs[imei] {
			continue
		}
		uniqueIMEIs[imei] = true
		devices = append(devices, entities.Device{IMEI: imei})
	}

	// La asociación many2many no pasa por la verificación de FKs del plugin: sin
	// esto se podría asociar un IMEI de otro tenant.
	if len(uniqueIMEIs) > 0 {
		imeis := make([]string, 0, len(uniqueIMEIs))
		for imei := range uniqueIMEIs {
			imeis = append(imeis, imei)
		}
		var found int64
		if err := s.db.WithContext(ctx).Model(&entities.Device{}).Where("imei IN ?", imeis).Count(&found).Error; err != nil {
			return dto.AlarmRuleResponse{}, err
		}
		if found != int64(len(imeis)) {
			return dto.AlarmRuleResponse{}, errors.New("uno o más dispositivos no existen")
		}
	}

	alarmRule := entities.AlarmRule{
		Name:        req.Name,
		AlarmTypeID: req.AlarmTypeID,
		Devices:     devices,
		SpeedLimit:  req.SpeedLimit,
		GeofenceID:  req.GeofenceID,
		TimeStart:   req.TimeStart,
		TimeEnd:     req.TimeEnd,
		DaysOfWeek:  days,
		IsActive:    req.IsActive,
		CreatedByID: req.CreatedByID,
	}

	if err := s.alarmRuleRepository.Create(ctx, &alarmRule); err != nil {
		return dto.AlarmRuleResponse{}, err
	}

	return dto.AlarmRuleResponse{
		ID:          alarmRule.ID,
		Name:        alarmRule.Name,
		AlarmTypeID: alarmRule.AlarmTypeID,
		DeviceIMEIs: req.DeviceIMEIs,
		SpeedLimit:  alarmRule.SpeedLimit,
		GeofenceID:  alarmRule.GeofenceID,
		TimeStart:   alarmRule.TimeStart,
		TimeEnd:     alarmRule.TimeEnd,
		DaysOfWeek:  alarmRule.DaysOfWeek,
		IsActive:    alarmRule.IsActive,
		CreatedByID: alarmRule.CreatedByID,
	}, nil
}

func (s *alarmRuleService) FindAll(ctx context.Context) ([]dto.AlarmRuleResponse, error) {
	alarmRules, err := s.alarmRuleRepository.FindAll(ctx)
	if err != nil {
		return nil, err
	}

	var responses []dto.AlarmRuleResponse
	for _, ar := range alarmRules {
		var imeis []string
		for _, dev := range ar.Devices {
			imeis = append(imeis, dev.IMEI)
		}
		responses = append(responses, dto.AlarmRuleResponse{
			ID:          ar.ID,
			Name:        ar.Name,
			AlarmTypeID: ar.AlarmTypeID,
			DeviceIMEIs: imeis,
			SpeedLimit:  ar.SpeedLimit,
			GeofenceID:  ar.GeofenceID,
			TimeStart:   ar.TimeStart,
			TimeEnd:     ar.TimeEnd,
			DaysOfWeek:  ar.DaysOfWeek,
			IsActive:    ar.IsActive,
			CreatedByID: ar.CreatedByID,
		})
	}
	return responses, nil
}
