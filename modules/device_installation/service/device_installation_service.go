package service

import (
	"context"
	"errors"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	auditService "github.com/Caknoooo/go-gin-clean-starter/modules/audit/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/repository"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

type DeviceInstallationService interface {
	Create(ctx context.Context, who actor.Actor, req dto.DeviceInstallationCreateRequest) (dto.DeviceInstallationResponse, error)
	QuickCreate(ctx context.Context, who actor.Actor, req dto.DeviceInstallationQuickCreateRequest) (dto.DeviceInstallationResponse, error)
	GetMine(ctx context.Context, userID uuid.UUID) ([]dto.DeviceInstallationMineResponse, error)
	GetAll(ctx context.Context) ([]dto.DeviceInstallationResponse, error)
	GetByIMEI(ctx context.Context, imei string) ([]dto.DeviceInstallationResponse, error)
	GetByVehicleID(ctx context.Context, vehicleID uuid.UUID) ([]dto.DeviceInstallationResponse, error)
	History(ctx context.Context, imei string, vehicleID *uuid.UUID) ([]dto.DeviceInstallationHistoryItem, error)
	Uninstall(ctx context.Context, who actor.Actor, installationID uuid.UUID, req dto.DeviceInstallationUninstallRequest) (dto.DeviceInstallationResponse, error)
}

type deviceInstallationService struct {
	repo repository.DeviceInstallationRepository
	log  auditService.ChangeLogService
}

func NewDeviceInstallationService(injector *do.Injector) (DeviceInstallationService, error) {
	return &deviceInstallationService{
		repo: do.MustInvoke[repository.DeviceInstallationRepository](injector),
		log:  do.MustInvoke[auditService.ChangeLogService](injector),
	}, nil
}

// ensureFree comprueba que ni el dispositivo ni el vehiculo tengan ya una instalacion activa.
func (s *deviceInstallationService) ensureFree(ctx context.Context, imei string, vehicleID uuid.UUID) error {
	if _, err := s.repo.FindActiveByIMEI(ctx, imei); err == nil {
		return ErrDeviceAlreadyInstalled
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	if _, err := s.repo.FindActiveByVehicleID(ctx, vehicleID); err == nil {
		return ErrVehicleHasDevice
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return nil
}

func (s *deviceInstallationService) ensureInstaller(ctx context.Context, who actor.Actor) error {
	if who.UserID == uuid.Nil {
		return ErrInstallerInvalid
	}
	if _, err := s.repo.FindUserByID(ctx, who.UserID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInstallerInvalid
		}
		return err
	}
	return nil
}

// register guarda la instalacion y deja constancia de quien la hizo.
func (s *deviceInstallationService) register(ctx context.Context, who actor.Actor, imei string, vehicleID uuid.UUID, reason *string) (dto.DeviceInstallationResponse, error) {
	installation := entities.DeviceInstallation{
		Imei:           imei,
		VehicleID:      vehicleID,
		UserCreationID: &who.UserID,
		InstallReason:  reason,
	}
	if err := s.repo.Create(ctx, &installation); err != nil {
		return dto.DeviceInstallationResponse{}, err
	}

	s.log.Record(ctx, auditService.Entry{
		Actor:    who,
		Entity:   auditService.EntityInstallation,
		EntityID: installation.InstallationID,
		Action:   entities.AuditActionCreate,
		After:    map[string]any{"imei": imei, "vehicle_id": vehicleID.String(), "install_reason": reason},
	})
	return s.mapToResponse(installation), nil
}

func (s *deviceInstallationService) Create(ctx context.Context, who actor.Actor, req dto.DeviceInstallationCreateRequest) (dto.DeviceInstallationResponse, error) {
	if err := s.ensureInstaller(ctx, who); err != nil {
		return dto.DeviceInstallationResponse{}, err
	}

	if _, err := s.repo.FindDeviceByIMEI(ctx, req.Imei); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.DeviceInstallationResponse{}, ErrDeviceNotRegistered
		}
		return dto.DeviceInstallationResponse{}, err
	}
	if _, err := s.repo.FindVehicleByID(ctx, req.VehicleID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.DeviceInstallationResponse{}, ErrVehicleNotFound
		}
		return dto.DeviceInstallationResponse{}, err
	}
	if err := s.ensureFree(ctx, req.Imei, req.VehicleID); err != nil {
		return dto.DeviceInstallationResponse{}, err
	}

	return s.register(ctx, who, req.Imei, req.VehicleID, req.InstallReason)
}

// QuickCreate permite crear una instalacion usando solo IMEI del dispositivo y chasis del vehiculo.
// Pensado para registro rapido desde la app movil.
func (s *deviceInstallationService) QuickCreate(ctx context.Context, who actor.Actor, req dto.DeviceInstallationQuickCreateRequest) (dto.DeviceInstallationResponse, error) {
	if err := s.ensureInstaller(ctx, who); err != nil {
		return dto.DeviceInstallationResponse{}, err
	}

	device, err := s.repo.FindDeviceByIMEI(ctx, req.Imei)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.DeviceInstallationResponse{}, ErrDeviceNotRegistered
		}
		return dto.DeviceInstallationResponse{}, err
	}
	vehicle, err := s.repo.FindVehicleByChassis(ctx, req.Chassis)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.DeviceInstallationResponse{}, ErrVehicleNotFound
		}
		return dto.DeviceInstallationResponse{}, err
	}
	if err := s.ensureFree(ctx, device.IMEI, vehicle.ID); err != nil {
		return dto.DeviceInstallationResponse{}, err
	}

	reason := req.InstallReason
	if reason == nil {
		defaultReason := "Instalación rápida desde app móvil"
		reason = &defaultReason
	}
	return s.register(ctx, who, device.IMEI, vehicle.ID, reason)
}

func (s *deviceInstallationService) GetAll(ctx context.Context) ([]dto.DeviceInstallationResponse, error) {
	installations, err := s.repo.FindAll(ctx)
	if err != nil {
		return nil, err
	}

	responses := make([]dto.DeviceInstallationResponse, 0)
	for _, installation := range installations {
		responses = append(responses, s.mapToResponse(installation))
	}

	return responses, nil
}

func (s *deviceInstallationService) GetMine(ctx context.Context, userID uuid.UUID) ([]dto.DeviceInstallationMineResponse, error) {
	// "Mine" = instalaciones que yo registré (user_creation_id)
	installations, err := s.repo.FindAllByCreatorUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	res := make([]dto.DeviceInstallationMineResponse, 0, len(installations))
	for _, inst := range installations {
		item := dto.DeviceInstallationMineResponse{
			InstallationID: inst.InstallationID,
			Imei:           inst.Imei,
			InstalledAt:    inst.InstalledAt,
			RemovedAt:      inst.RemovedAt,
			InstallReason:  inst.InstallReason,
			RemovalReason:  inst.RemovalReason,
			WorkOrderID:    inst.WorkOrderID,
			Notes:          inst.Notes,
			Status:         inst.Status,
		}

		if inst.Device != nil {
			item.Device = &dto.DeviceInstallationDeviceInfo{
				IMEI:            inst.Device.IMEI,
				Model:           inst.Device.Model,
				SimPhoneNumber:  inst.Device.SimPhoneNumber,
				SimICCID:        inst.Device.SimICCID,
				SimProvider:     inst.Device.SimProvider,
				Protocol:        inst.Device.Protocol,
				FirmwareVersion: inst.Device.FirmwareVersion,
			}
		}

		if inst.Vehicle != nil {
			v := &dto.DeviceInstallationVehicleInfo{
				ID:          inst.Vehicle.ID,
				Placa:       inst.Vehicle.PlateText(),
				Chassis:     inst.Vehicle.Chassis,
				Description: inst.Vehicle.Description,
				Year:        inst.Vehicle.Year,
				KmLiter:     inst.Vehicle.KmLiter,
				Color:       inst.Vehicle.Color,
				PhotoURL:    inst.Vehicle.PhotoURL,
			}

			if inst.Vehicle.User != nil {
				v.Owner = &dto.DeviceInstallationOwnerInfo{
					ID:    inst.Vehicle.User.ID,
					Name:  inst.Vehicle.User.Name,
					Email: inst.Vehicle.User.Email,
				}
			}

			if inst.Vehicle.Model != nil {
				m := &dto.DeviceInstallationModelInfo{
					ID:   inst.Vehicle.Model.ID,
					Name: inst.Vehicle.Model.ModelName,
				}
				if inst.Vehicle.Model.Make != nil {
					m.Make = &dto.DeviceInstallationMakeInfo{
						ID:   inst.Vehicle.Model.Make.ID,
						Name: inst.Vehicle.Model.Make.MakeName,
					}
				}
				v.Model = m
			}

			item.Vehicle = v
		}

		res = append(res, item)
	}

	return res, nil
}

func (s *deviceInstallationService) GetByIMEI(ctx context.Context, imei string) ([]dto.DeviceInstallationResponse, error) {
	installations, err := s.repo.FindByIMEI(ctx, imei)
	if err != nil {
		return nil, err
	}

	responses := make([]dto.DeviceInstallationResponse, 0)
	for _, installation := range installations {
		responses = append(responses, s.mapToResponse(installation))
	}

	return responses, nil
}

func (s *deviceInstallationService) GetByVehicleID(ctx context.Context, vehicleID uuid.UUID) ([]dto.DeviceInstallationResponse, error) {
	installations, err := s.repo.FindByVehicleID(ctx, vehicleID)
	if err != nil {
		return nil, err
	}

	responses := make([]dto.DeviceInstallationResponse, 0)
	for _, installation := range installations {
		responses = append(responses, s.mapToResponse(installation))
	}

	return responses, nil
}

func (s *deviceInstallationService) Uninstall(ctx context.Context, who actor.Actor, installationID uuid.UUID, req dto.DeviceInstallationUninstallRequest) (dto.DeviceInstallationResponse, error) {
	installation, err := s.repo.FindByID(ctx, installationID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.DeviceInstallationResponse{}, ErrInstallationNotFound
		}
		return dto.DeviceInstallationResponse{}, err
	}
	if installation.RemovedAt != nil {
		return dto.DeviceInstallationResponse{}, ErrAlreadyUninstalled
	}

	now := time.Now()
	installation.RemovedAt = &now
	installation.RemovalReason = req.RemovalReason
	if err := s.repo.Update(ctx, installation); err != nil {
		return dto.DeviceInstallationResponse{}, err
	}

	s.log.Record(ctx, auditService.Entry{
		Actor:    who,
		Entity:   auditService.EntityInstallation,
		EntityID: installation.InstallationID,
		Action:   entities.AuditActionUpdate,
		Before:   map[string]any{"removed_at": nil},
		After:    map[string]any{"removed_at": now, "removal_reason": req.RemovalReason},
	})
	return s.mapToResponse(*installation), nil
}

func (s *deviceInstallationService) History(ctx context.Context, imei string, vehicleID *uuid.UUID) ([]dto.DeviceInstallationHistoryItem, error) {
	if imei == "" && vehicleID == nil {
		return nil, ErrHistoryFilterRequired
	}

	installations, err := s.repo.FindHistory(ctx, imei, vehicleID)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(installations))
	for _, installation := range installations {
		if installation.RemovedAt != nil {
			ids = append(ids, installation.InstallationID.String())
		}
	}
	removals, err := s.log.LatestByEntities(ctx, auditService.EntityInstallation, ids, entities.AuditActionUpdate)
	if err != nil {
		return nil, err
	}

	people, err := s.peopleByID(ctx, installations, removals)
	if err != nil {
		return nil, err
	}

	items := make([]dto.DeviceInstallationHistoryItem, 0, len(installations))
	for _, installation := range installations {
		item := dto.DeviceInstallationHistoryItem{
			InstallationID: installation.InstallationID,
			Imei:           installation.Imei,
			InstalledAt:    installation.InstalledAt,
			RemovedAt:      installation.RemovedAt,
			InstallReason:  installation.InstallReason,
			RemovalReason:  installation.RemovalReason,
			Vehicle:        historyVehicle(installation.Vehicle),
		}
		if installation.UserCreationID != nil {
			item.InstalledBy = people[*installation.UserCreationID]
		}
		if removal, ok := removals[installation.InstallationID.String()]; ok && removal.ActorID != nil {
			item.RemovedBy = people[*removal.ActorID]
		}
		items = append(items, item)
	}
	return items, nil
}

// peopleByID resuelve en una sola consulta los nombres de quienes instalaron o retiraron.
func (s *deviceInstallationService) peopleByID(ctx context.Context, installations []entities.DeviceInstallation, removals map[string]entities.AuditLog) (map[uuid.UUID]*dto.HistoryPerson, error) {
	wanted := make(map[uuid.UUID]struct{})
	for _, installation := range installations {
		if installation.UserCreationID != nil {
			wanted[*installation.UserCreationID] = struct{}{}
		}
	}
	for _, removal := range removals {
		if removal.ActorID != nil {
			wanted[*removal.ActorID] = struct{}{}
		}
	}

	ids := make([]uuid.UUID, 0, len(wanted))
	for id := range wanted {
		ids = append(ids, id)
	}
	users, err := s.repo.FindUsersByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	people := make(map[uuid.UUID]*dto.HistoryPerson, len(users))
	for _, user := range users {
		people[user.ID] = &dto.HistoryPerson{ID: user.ID, Name: user.Name, Role: user.Role}
	}
	return people, nil
}

func historyVehicle(vehicle *entities.Vehicle) dto.HistoryVehicleInfo {
	if vehicle == nil {
		return dto.HistoryVehicleInfo{}
	}
	info := dto.HistoryVehicleInfo{ID: vehicle.ID, Placa: vehicle.PlateText(), Color: vehicle.Color}
	if vehicle.Model != nil {
		info.Model = vehicle.Model.ModelName
		if vehicle.Model.Make != nil {
			info.Make = vehicle.Model.Make.MakeName
		}
	}
	return info
}

func (s *deviceInstallationService) mapToResponse(di entities.DeviceInstallation) dto.DeviceInstallationResponse {
	return dto.DeviceInstallationResponse{
		InstallationID: di.InstallationID,
		Imei:           di.Imei,
		VehicleID:      di.VehicleID,
		InstalledAt:    di.InstalledAt,
		RemovedAt:      di.RemovedAt,
		InstallReason:  di.InstallReason,
		RemovalReason:  di.RemovalReason,
		CreatedAt:      di.CreatedAt,
		UpdatedAt:      di.UpdatedAt,
		Status:         di.Status,
	}
}
