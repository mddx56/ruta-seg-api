package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	auditService "github.com/Caknoooo/go-gin-clean-starter/modules/audit/service"
	tenantService "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle/repository"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

var (
	ErrVehicleNotFound = errors.New("No encontramos ese vehículo.")
	ErrForbidden       = errors.New("No tienes permiso para hacer esto.")
)

type VehicleService interface {
	Create(ctx context.Context, who actor.Actor, req dto.VehicleCreateRequest) (dto.VehicleResponse, error)
	Update(ctx context.Context, who actor.Actor, req dto.VehicleUpdateRequest) (dto.VehicleResponse, error)
	ChangeStatus(ctx context.Context, who actor.Actor, id uuid.UUID) error
	FindAll(ctx context.Context) ([]dto.VehicleResponse, error)
	GetSimple(ctx context.Context, available bool) ([]dto.VehicleSimpleResponse, error)
	FindByID(ctx context.Context, who actor.Actor, id uuid.UUID) (dto.VehicleResponse, error)
	History(ctx context.Context, id uuid.UUID) ([]entities.AuditLog, error)
	FindByUserID(ctx context.Context, userID uuid.UUID) ([]dto.VehicleResponse, error)
	FindByChassisFull(ctx context.Context, chassis string) (dto.VehicleFullResponse, error)
}

type vehicleService struct {
	repo    repository.VehicleRepository
	tenants tenantService.TenantService
	audit   auditService.ChangeLogService
}

func NewVehicleService(injector *do.Injector) (VehicleService, error) {
	repo := do.MustInvoke[repository.VehicleRepository](injector)
	return &vehicleService{
		repo:    repo,
		tenants: do.MustInvoke[tenantService.TenantService](injector),
		audit:   do.MustInvoke[auditService.ChangeLogService](injector),
	}, nil
}

func vehicleSnapshot(vehicle entities.Vehicle) map[string]any {
	return map[string]any{
		"placa":       vehicle.PlateText(),
		"chasis":      textOrEmpty(vehicle.Chassis),
		"color":       textOrEmpty(vehicle.Color),
		"description": textOrEmpty(vehicle.Description),
		"year":        intOrZero(vehicle.Year),
		"km_liter":    floatOrZero(vehicle.KmLiter),
		"user_id":     vehicle.UserID.String(),
		"model_id":    vehicle.ModelID.String(),
	}
}

func textOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func intOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func floatOrZero(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

// changedFields devuelve solo los campos que cambiaron, antes y después.
func changedFields(before, after map[string]any) (map[string]any, map[string]any) {
	previous, current := map[string]any{}, map[string]any{}
	for key, value := range after {
		if before[key] != value {
			previous[key] = before[key]
			current[key] = value
		}
	}
	return previous, current
}

func (s *vehicleService) Create(ctx context.Context, who actor.Actor, req dto.VehicleCreateRequest) (dto.VehicleResponse, error) {
	if who.OwnsOnly() {
		req.UserID = who.UserID
	}
	settings, err := s.tenants.Settings(ctx)
	if err != nil {
		return dto.VehicleResponse{}, err
	}

	req.Placa = strings.ToUpper(strings.TrimSpace(req.Placa))
	if req.Placa == "" && settings.Vehicle.IsPlateRequired() {
		return dto.VehicleResponse{}, fmt.Errorf(dto.MESSAGE_FAILED_PLATE_REQUIRED)
	}
	if req.Placa != "" {
		if _, err := s.repo.FindByPlaca(ctx, req.Placa); err == nil {
			return dto.VehicleResponse{}, fmt.Errorf(dto.MESSAGE_FAILED_DUPLICATE_PLACA)
		}
	}

	// Normalizar y verificar Chasis
	if req.Chassis != nil {
		normalizedChassis := strings.ToUpper(strings.TrimSpace(*req.Chassis))
		if normalizedChassis == "" {
			req.Chassis = nil
		} else {
			req.Chassis = &normalizedChassis
			// Verificar si el chasis ya existe
			if _, err := s.repo.FindByChassis(ctx, *req.Chassis); err == nil {
				return dto.VehicleResponse{}, fmt.Errorf(dto.MESSAGE_FAILED_DUPLICATE_CHASSIS)
			}
		}
	}
	if req.Chassis == nil && settings.Vehicle.IsChassisRequired() {
		return dto.VehicleResponse{}, fmt.Errorf(dto.MESSAGE_FAILED_CHASSIS_REQUIRED)
	}

	vehicle := entities.Vehicle{
		Placa:       optionalText(req.Placa),
		Description: req.Description,
		Year:        req.Year,
		KmLiter:     req.KmLiter,
		Chassis:     req.Chassis,
		Color:       req.Color,
		PhotoURL:    req.PhotoURL,
		UserID:      req.UserID,
		ModelID:     req.ModelID,
		CreatedByID: who.ID(),
		UpdatedByID: who.ID(),
	}

	if err := s.repo.Create(ctx, &vehicle); err != nil {
		return dto.VehicleResponse{}, err
	}
	s.audit.Record(ctx, auditService.Entry{
		Actor: who, Entity: auditService.EntityVehicle, EntityID: vehicle.ID,
		Action: entities.AuditActionCreate, After: vehicleSnapshot(vehicle),
	})

	// Fetch again to get relations
	vehicle, err = s.repo.FindByID(ctx, vehicle.ID)
	if err != nil {
		return dto.VehicleResponse{}, err
	}

	return s.mapToResponse(vehicle), nil
}

func (s *vehicleService) findAccessible(ctx context.Context, who actor.Actor, id uuid.UUID) (entities.Vehicle, error) {
	vehicle, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entities.Vehicle{}, ErrVehicleNotFound
		}
		return entities.Vehicle{}, err
	}
	if !who.CanAccess(vehicle.UserID) {
		return entities.Vehicle{}, ErrVehicleNotFound
	}
	return vehicle, nil
}

func (s *vehicleService) Update(ctx context.Context, who actor.Actor, req dto.VehicleUpdateRequest) (dto.VehicleResponse, error) {
	vehicle, err := s.findAccessible(ctx, who, req.ID)
	if err != nil {
		return dto.VehicleResponse{}, err
	}
	before := vehicleSnapshot(vehicle)

	if who.OwnsOnly() {
		// Placa y chasis solo se pueden completar si todavía no se registraron; el dueño nunca cambia.
		if vehicle.PlateText() != "" {
			req.Placa = ""
		}
		if textOrEmpty(vehicle.Chassis) != "" {
			req.Chassis = nil
		}
		req.UserID = uuid.Nil
	}

	req.Placa = strings.ToUpper(strings.TrimSpace(req.Placa))
	if req.Placa != "" {
		// Verificar duplicado de placa al actualizar
		if existing, err := s.repo.FindByPlaca(ctx, req.Placa); err == nil {
			if existing.ID != req.ID {
				return dto.VehicleResponse{}, fmt.Errorf(dto.MESSAGE_FAILED_DUPLICATE_PLACA)
			}
		}
		vehicle.Placa = &req.Placa
	}
	if req.Description != nil {
		vehicle.Description = req.Description
	}
	if req.Year != nil {
		vehicle.Year = req.Year
	}
	if req.KmLiter != nil {
		vehicle.KmLiter = req.KmLiter
	}
	if req.Chassis != nil {
		// Verificar duplicado de chasis al actualizar
		normalizedChassis := strings.ToUpper(strings.TrimSpace(*req.Chassis))
		if normalizedChassis == "" {
			req.Chassis = nil
		} else {
			req.Chassis = &normalizedChassis
			if existing, err := s.repo.FindByChassis(ctx, *req.Chassis); err == nil {
				if existing.ID != req.ID {
					return dto.VehicleResponse{}, fmt.Errorf(dto.MESSAGE_FAILED_DUPLICATE_CHASSIS)
				}
			}
		}
		vehicle.Chassis = req.Chassis
	}
	if req.Color != nil {
		vehicle.Color = req.Color
	}
	if req.PhotoURL != nil {
		vehicle.PhotoURL = req.PhotoURL
	}
	if req.UserID != uuid.Nil {
		vehicle.UserID = req.UserID
	}
	if req.ModelID != uuid.Nil {
		vehicle.ModelID = req.ModelID
	}

	vehicle.UpdatedByID = who.ID()

	if err := s.repo.Update(ctx, &vehicle); err != nil {
		return dto.VehicleResponse{}, err
	}

	if previous, current := changedFields(before, vehicleSnapshot(vehicle)); len(current) > 0 {
		s.audit.Record(ctx, auditService.Entry{
			Actor: who, Entity: auditService.EntityVehicle, EntityID: vehicle.ID,
			Action: entities.AuditActionUpdate, Before: previous, After: current,
		})
	}

	// Fetch again to get updated relations
	vehicle, err = s.repo.FindByID(ctx, vehicle.ID)
	if err != nil {
		return dto.VehicleResponse{}, err
	}

	return s.mapToResponse(vehicle), nil
}

func (s *vehicleService) ChangeStatus(ctx context.Context, who actor.Actor, id uuid.UUID) error {
	if who.OwnsOnly() {
		return ErrForbidden
	}
	if err := s.repo.ChangeStatus(ctx, id); err != nil {
		return err
	}
	s.audit.Record(ctx, auditService.Entry{
		Actor: who, Entity: auditService.EntityVehicle, EntityID: id,
		Action: entities.AuditActionDelete,
	})
	return nil
}

func (s *vehicleService) History(ctx context.Context, id uuid.UUID) ([]entities.AuditLog, error) {
	return s.audit.History(ctx, auditService.EntityVehicle, id, auditService.DefaultHistoryLimit)
}

func (s *vehicleService) FindAll(ctx context.Context) ([]dto.VehicleResponse, error) {
	vehicles, err := s.repo.FindAll(ctx)
	if err != nil {
		return nil, err
	}

	responses := make([]dto.VehicleResponse, 0)
	for _, vehicle := range vehicles {
		responses = append(responses, s.mapToResponse(vehicle))
	}

	return responses, nil
}

func (s *vehicleService) GetSimple(ctx context.Context, available bool) ([]dto.VehicleSimpleResponse, error) {
	vehicles, err := s.repo.FindAllSimple(ctx, available)
	if err != nil {
		return nil, err
	}

	responses := make([]dto.VehicleSimpleResponse, 0)
	for _, vehicle := range vehicles {
		modelName := ""
		makeName := ""

		if vehicle.Model != nil {
			modelName = vehicle.Model.ModelName
			if vehicle.Model.Make != nil {
				makeName = vehicle.Model.Make.MakeName
			}
		}

		responses = append(responses, dto.VehicleSimpleResponse{
			ID:        vehicle.ID,
			Placa:     vehicle.PlateText(),
			Chassis:   vehicle.Chassis,
			ModelName: modelName,
			MakeName:  makeName,
		})
	}

	return responses, nil
}

func (s *vehicleService) FindByUserID(ctx context.Context, userID uuid.UUID) ([]dto.VehicleResponse, error) {
	vehicles, err := s.repo.FindByUserID(ctx, userID)
	if err != nil {
		return []dto.VehicleResponse{}, err
	}

	responses := make([]dto.VehicleResponse, 0)
	for _, v := range vehicles {
		res := s.mapToResponse(v)
		if len(v.Installations) > 0 {
			inst := v.Installations[0]
			imei := inst.Imei
			res.ActiveInstallation = &dto.VehicleInstallationInfo{
				InstallationID: inst.InstallationID,
				DeviceIMEI:     imei,
				InstalledAt:    inst.InstalledAt,
			}
		}
		responses = append(responses, res)
	}
	return responses, nil
}

func (s *vehicleService) FindByID(ctx context.Context, who actor.Actor, id uuid.UUID) (dto.VehicleResponse, error) {
	vehicle, err := s.findAccessible(ctx, who, id)
	if err != nil {
		return dto.VehicleResponse{}, err
	}

	return s.mapToResponse(vehicle), nil
}

func (s *vehicleService) FindByChassisFull(ctx context.Context, chassis string) (dto.VehicleFullResponse, error) {
	vehicle, err := s.repo.FindByChassisFull(ctx, chassis)
	if err != nil {
		return dto.VehicleFullResponse{}, err
	}

	base := s.mapToResponse(vehicle)
	res := dto.VehicleFullResponse{
		Vehicle:                  base,
		AvailableForInstallation: true,
	}

	if vehicle.Model != nil && vehicle.Model.VehicleType != nil {
		res.VehicleType = &dto.VehicleTypeInfo{
			ID:         vehicle.Model.VehicleType.ID,
			Name:       vehicle.Model.VehicleType.TypeName,
			IconWeb:    vehicle.Model.VehicleType.IconWeb,
			IconMobile: vehicle.Model.VehicleType.IconMobile,
			Color:      vehicle.Model.VehicleType.Color,
		}
	}

	// Active installation (if any)
	if len(vehicle.Installations) > 0 {
		res.AvailableForInstallation = false
		inst := vehicle.Installations[0]
		active := &dto.VehicleFullInstallationInfo{
			InstallationID: inst.InstallationID,
			InstalledAt:    inst.InstalledAt,
			InstallReason:  inst.InstallReason,
		}
		if inst.Device != nil {
			active.Device = &dto.VehicleFullDeviceInfo{
				IMEI:           inst.Device.IMEI,
				Model:          inst.Device.Model,
				SimPhoneNumber: inst.Device.SimPhoneNumber,
				SimProvider:    inst.Device.SimProvider,
			}
		}
		res.ActiveInstallation = active
	}

	return res, nil
}

func (s *vehicleService) mapToResponse(vehicle entities.Vehicle) dto.VehicleResponse {
	response := dto.VehicleResponse{
		ID:          vehicle.ID,
		Placa:       vehicle.PlateText(),
		Description: vehicle.Description,
		Year:        vehicle.Year,
		KmLiter:     vehicle.KmLiter,
		Chassis:     vehicle.Chassis,
		Color:       vehicle.Color,
		PhotoURL:    vehicle.PhotoURL,
		CreatedAt:   vehicle.CreatedAt,
		UpdatedAt:   vehicle.UpdatedAt,
		Status:      vehicle.Status,
	}

	if vehicle.User != nil {
		response.User = &dto.UserInfo{
			ID:       vehicle.User.ID,
			Name:     vehicle.User.Name,
			Email:    vehicle.User.Email,
			ImageURL: vehicle.User.ImageUrl,
		}
	}

	if vehicle.Model != nil {
		modelInfo := &dto.ModelInfo{
			ID:        vehicle.Model.ID,
			ModelName: vehicle.Model.ModelName,
			EngineCC:  vehicle.Model.EngineCC,
		}
		if vehicle.Model.VehicleType != nil {
			modelInfo.VehicleType = &dto.VehicleTypeInfo{ID: vehicle.Model.VehicleType.ID, Name: vehicle.Model.VehicleType.TypeName, IconWeb: vehicle.Model.VehicleType.IconWeb, IconMobile: vehicle.Model.VehicleType.IconMobile, Color: vehicle.Model.VehicleType.Color}
		}
		if vehicle.Model.Subtype != nil {
			modelInfo.Subtype = &dto.SubtypeInfo{ID: vehicle.Model.Subtype.ID, Name: vehicle.Model.Subtype.Name}
		}

		if vehicle.Model.Make != nil {
			modelInfo.Make = &dto.MakeInfo{
				ID:       vehicle.Model.Make.ID,
				MakeName: vehicle.Model.Make.MakeName,
			}
		}

		response.Model = modelInfo
	}

	for _, installation := range vehicle.Installations {
		if installation.RemovedAt == nil {
			response.ActiveInstallation = &dto.VehicleInstallationInfo{
				InstallationID: installation.InstallationID,
				DeviceIMEI:     installation.Imei,
				InstalledAt:    installation.InstalledAt,
			}
			break
		}
	}

	return response
}

func optionalText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
