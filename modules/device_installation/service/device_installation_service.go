package service

import (
	"context"
	"errors"
	"log/slog"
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
	ActiveReport(ctx context.Context) ([]dto.DeviceInstallationReportRow, error)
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

// ensureFree comprueba, con las filas ya bloqueadas, que ni el dispositivo ni el vehiculo tengan una instalacion activa.
func ensureFree(tx repository.InstallationTx, imei string, vehicleID uuid.UUID) error {
	if _, err := tx.FindActiveByIMEI(imei); err == nil {
		return ErrDeviceAlreadyInstalled
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	if _, err := tx.FindActiveByVehicleID(vehicleID); err == nil {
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

// install registra la instalacion de forma atomica: bloquea dispositivo y vehiculo (siempre en ese orden),
// valida que esten activos y libres, y guarda instalacion y auditoria en la misma transaccion.
func (s *deviceInstallationService) install(ctx context.Context, who actor.Actor, imei string, vehicleID uuid.UUID, reason *string) (dto.DeviceInstallationResponse, error) {
	var installation entities.DeviceInstallation
	err := s.repo.Transaction(ctx, func(tx repository.InstallationTx) error {
		device, err := tx.LockDevice(imei)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrDeviceNotRegistered
			}
			return err
		}
		if !device.Status {
			return ErrDeviceInactive
		}

		vehicle, err := tx.LockVehicle(vehicleID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrVehicleNotFound
			}
			return err
		}
		if !vehicle.Status {
			return ErrVehicleInactive
		}

		if err := ensureFree(tx, device.IMEI, vehicle.ID); err != nil {
			return err
		}

		installation = entities.DeviceInstallation{
			Imei:           device.IMEI,
			VehicleID:      vehicle.ID,
			UserCreationID: &who.UserID,
			InstallReason:  reason,
		}
		if err := tx.Create(&installation); err != nil {
			return err
		}
		return s.log.RecordTx(ctx, tx.DB(), auditService.Entry{
			Actor:    who,
			Entity:   auditService.EntityInstallation,
			EntityID: installation.InstallationID,
			Action:   entities.AuditActionCreate,
			After:    map[string]any{"imei": installation.Imei, "vehicle_id": vehicle.ID.String(), "install_reason": reason},
		})
	})
	if err != nil {
		s.logFailure(ctx, who, "instalación", err, "imei", imei, "vehicle_id", vehicleID.String())
		return dto.DeviceInstallationResponse{}, err
	}
	slog.InfoContext(ctx, "instalación creada", "installation_id", installation.InstallationID.String(), "imei", installation.Imei, "vehicle_id", vehicleID.String(), "user_id", who.UserID.String())
	return s.mapToResponse(installation), nil
}

// logFailure deja en el log por qué no se pudo operar: warn si es una regla de negocio, error si es una falla inesperada.
func (s *deviceInstallationService) logFailure(ctx context.Context, who actor.Actor, operation string, err error, attrs ...any) {
	attrs = append(attrs, "user_id", who.UserID.String(), "reason", err.Error())
	for _, known := range KnownErrors {
		if errors.Is(err, known) {
			slog.WarnContext(ctx, operation+" rechazada", attrs...)
			return
		}
	}
	slog.ErrorContext(ctx, operation+" falló", attrs...)
}

func (s *deviceInstallationService) Create(ctx context.Context, who actor.Actor, req dto.DeviceInstallationCreateRequest) (dto.DeviceInstallationResponse, error) {
	if err := s.ensureInstaller(ctx, who); err != nil {
		return dto.DeviceInstallationResponse{}, err
	}
	return s.install(ctx, who, req.Imei, req.VehicleID, req.InstallReason)
}

// QuickCreate permite crear una instalacion usando solo IMEI del dispositivo y chasis del vehiculo.
// Pensado para registro rapido desde la app movil.
func (s *deviceInstallationService) QuickCreate(ctx context.Context, who actor.Actor, req dto.DeviceInstallationQuickCreateRequest) (dto.DeviceInstallationResponse, error) {
	if err := s.ensureInstaller(ctx, who); err != nil {
		return dto.DeviceInstallationResponse{}, err
	}

	vehicle, err := s.repo.FindVehicleByChassis(ctx, req.Chassis)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.DeviceInstallationResponse{}, ErrVehicleNotFound
		}
		return dto.DeviceInstallationResponse{}, err
	}

	reason := req.InstallReason
	if reason == nil {
		defaultReason := "Instalación rápida desde app móvil"
		reason = &defaultReason
	}
	return s.install(ctx, who, req.Imei, vehicle.ID, reason)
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
	var installation *entities.DeviceInstallation
	now := time.Now()
	err := s.repo.Transaction(ctx, func(tx repository.InstallationTx) error {
		found, err := tx.LockInstallation(installationID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInstallationNotFound
			}
			return err
		}
		if found.RemovedAt != nil {
			return ErrAlreadyUninstalled
		}
		if err := tx.MarkRemoved(found.InstallationID, now, req.RemovalReason); err != nil {
			return err
		}
		found.RemovedAt = &now
		found.RemovalReason = req.RemovalReason
		installation = found

		return s.log.RecordTx(ctx, tx.DB(), auditService.Entry{
			Actor:    who,
			Entity:   auditService.EntityInstallation,
			EntityID: found.InstallationID,
			Action:   entities.AuditActionUpdate,
			Before:   map[string]any{"removed_at": nil},
			After:    map[string]any{"removed_at": now, "removal_reason": req.RemovalReason},
		})
	})
	if err != nil {
		s.logFailure(ctx, who, "desinstalación", err, "installation_id", installationID.String())
		return dto.DeviceInstallationResponse{}, err
	}
	slog.InfoContext(ctx, "dispositivo desinstalado", "installation_id", installation.InstallationID.String(), "imei", installation.Imei, "vehicle_id", installation.VehicleID.String(), "user_id", who.UserID.String())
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

func (s *deviceInstallationService) ActiveReport(ctx context.Context) ([]dto.DeviceInstallationReportRow, error) {
	installations, err := s.repo.FindAllActive(ctx)
	if err != nil {
		return nil, err
	}

	rows := make([]dto.DeviceInstallationReportRow, 0, len(installations))
	for _, installation := range installations {
		rows = append(rows, reportRow(installation))
	}
	return rows, nil
}

func reportRow(installation entities.DeviceInstallation) dto.DeviceInstallationReportRow {
	vehicle := historyVehicle(installation.Vehicle)
	row := dto.DeviceInstallationReportRow{
		Make:        vehicle.Make,
		Model:       vehicle.Model,
		Color:       vehicle.Color,
		Placa:       vehicle.Placa,
		InstalledAt: installation.InstalledAt,
		Note:        installation.InstallReason,
	}
	if installation.Vehicle == nil {
		return row
	}
	row.Year = installation.Vehicle.Year
	row.Chassis = installation.Vehicle.Chassis
	if installation.Vehicle.User != nil {
		row.Company = installation.Vehicle.User.Name
	}
	return row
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
