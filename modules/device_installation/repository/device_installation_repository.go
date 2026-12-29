package repository

import (
	"context"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type DeviceInstallationRepository interface {
	// Transaction ejecuta fn atómicamente; si devuelve error, se revierte todo.
	Transaction(ctx context.Context, fn func(tx InstallationTx) error) error
	FindAll(ctx context.Context) ([]entities.DeviceInstallation, error)
	FindByIMEI(ctx context.Context, imei string) ([]entities.DeviceInstallation, error)
	FindByVehicleID(ctx context.Context, vehicleID uuid.UUID) ([]entities.DeviceInstallation, error)
	FindActiveByIMEI(ctx context.Context, imei string) (*entities.DeviceInstallation, error)
	FindActiveByVehicleID(ctx context.Context, vehicleID uuid.UUID) (*entities.DeviceInstallation, error)
	FindByID(ctx context.Context, id uuid.UUID) (*entities.DeviceInstallation, error)
	FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]entities.DeviceInstallation, error)
	FindAllByCreatorUserID(ctx context.Context, userID uuid.UUID) ([]entities.DeviceInstallation, error)
	FindDeviceByIMEI(ctx context.Context, imei string) (*entities.Device, error)
	FindVehicleByChassis(ctx context.Context, chassis string) (*entities.Vehicle, error)
	FindUserByID(ctx context.Context, id uuid.UUID) (*entities.User, error)
	FindVehicleByID(ctx context.Context, id uuid.UUID) (*entities.Vehicle, error)
	FindUsersByIDs(ctx context.Context, ids []uuid.UUID) ([]entities.User, error)
	FindHistory(ctx context.Context, imei string, vehicleID *uuid.UUID) ([]entities.DeviceInstallation, error)
	FindAllActive(ctx context.Context) ([]entities.DeviceInstallation, error)
}

// InstallationTx son las operaciones que deben ocurrir juntas y con filas bloqueadas al instalar o desinstalar.
type InstallationTx interface {
	DB() *gorm.DB
	LockDevice(imei string) (*entities.Device, error)
	LockVehicle(id uuid.UUID) (*entities.Vehicle, error)
	LockInstallation(id uuid.UUID) (*entities.DeviceInstallation, error)
	FindActiveByIMEI(imei string) (*entities.DeviceInstallation, error)
	FindActiveByVehicleID(vehicleID uuid.UUID) (*entities.DeviceInstallation, error)
	Create(di *entities.DeviceInstallation) error
	MarkRemoved(id uuid.UUID, removedAt time.Time, reason *string) error
}

const maxHistoryRows = 200

type deviceInstallationRepository struct {
	db *gorm.DB
}

func NewDeviceInstallationRepository(injector *do.Injector) (DeviceInstallationRepository, error) {
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	return &deviceInstallationRepository{db: db}, nil
}

func (r *deviceInstallationRepository) Transaction(ctx context.Context, fn func(tx InstallationTx) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&installationTx{db: tx})
	})
}

type installationTx struct {
	db *gorm.DB
}

var forUpdate = clause.Locking{Strength: "UPDATE"}

func (t *installationTx) DB() *gorm.DB { return t.db }

func (t *installationTx) LockDevice(imei string) (*entities.Device, error) {
	var device entities.Device
	if err := t.db.Clauses(forUpdate).Where("imei = ?", imei).First(&device).Error; err != nil {
		return nil, err
	}
	return &device, nil
}

func (t *installationTx) LockVehicle(id uuid.UUID) (*entities.Vehicle, error) {
	var vehicle entities.Vehicle
	if err := t.db.Clauses(forUpdate).Where("id = ?", id).First(&vehicle).Error; err != nil {
		return nil, err
	}
	return &vehicle, nil
}

func (t *installationTx) LockInstallation(id uuid.UUID) (*entities.DeviceInstallation, error) {
	var installation entities.DeviceInstallation
	err := t.db.Clauses(forUpdate).
		Where("installation_id = ?", id).
		Preload("Device").
		Preload("Vehicle").
		First(&installation).Error
	if err != nil {
		return nil, err
	}
	return &installation, nil
}

func (t *installationTx) FindActiveByIMEI(imei string) (*entities.DeviceInstallation, error) {
	var installation entities.DeviceInstallation
	if err := t.db.Scopes(entities.ActiveInstallation).Where("imei = ?", imei).First(&installation).Error; err != nil {
		return nil, err
	}
	return &installation, nil
}

func (t *installationTx) FindActiveByVehicleID(vehicleID uuid.UUID) (*entities.DeviceInstallation, error) {
	var installation entities.DeviceInstallation
	if err := t.db.Scopes(entities.ActiveInstallation).Where("vehicle_id = ?", vehicleID).First(&installation).Error; err != nil {
		return nil, err
	}
	return &installation, nil
}

func (t *installationTx) Create(di *entities.DeviceInstallation) error {
	return t.db.Create(di).Error
}

func (t *installationTx) MarkRemoved(id uuid.UUID, removedAt time.Time, reason *string) error {
	result := t.db.Model(&entities.DeviceInstallation{}).
		Where("installation_id = ?", id).
		Updates(map[string]any{"removed_at": removedAt, "removal_reason": reason})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *deviceInstallationRepository) FindAll(ctx context.Context) ([]entities.DeviceInstallation, error) {
	var installations []entities.DeviceInstallation
	err := r.db.WithContext(ctx).
		Preload("Device").
		Preload("Vehicle").
		Find(&installations).Error
	return installations, err
}

func (r *deviceInstallationRepository) FindByIMEI(ctx context.Context, imei string) ([]entities.DeviceInstallation, error) {
	var installations []entities.DeviceInstallation
	err := r.db.WithContext(ctx).
		Where("imei = ?", imei).
		Preload("Vehicle").
		Find(&installations).Error
	return installations, err
}

func (r *deviceInstallationRepository) FindByVehicleID(ctx context.Context, vehicleID uuid.UUID) ([]entities.DeviceInstallation, error) {
	var installations []entities.DeviceInstallation
	err := r.db.WithContext(ctx).
		Where("vehicle_id = ?", vehicleID).
		Preload("Device").
		Find(&installations).Error
	return installations, err
}

func (r *deviceInstallationRepository) FindActiveByIMEI(ctx context.Context, imei string) (*entities.DeviceInstallation, error) {
	var installation entities.DeviceInstallation
	err := r.db.WithContext(ctx).
		Scopes(entities.ActiveInstallation).
		Where("imei = ?", imei).
		Preload("Vehicle").
		First(&installation).Error
	if err != nil {
		return nil, err
	}
	return &installation, nil
}

func (r *deviceInstallationRepository) FindActiveByVehicleID(ctx context.Context, vehicleID uuid.UUID) (*entities.DeviceInstallation, error) {
	var installation entities.DeviceInstallation
	err := r.db.WithContext(ctx).
		Scopes(entities.ActiveInstallation).
		Where("vehicle_id = ?", vehicleID).
		Preload("Device").
		First(&installation).Error
	if err != nil {
		return nil, err
	}
	return &installation, nil
}

func (r *deviceInstallationRepository) FindByID(ctx context.Context, id uuid.UUID) (*entities.DeviceInstallation, error) {
	var installation entities.DeviceInstallation
	err := r.db.WithContext(ctx).
		Where("installation_id = ?", id).
		Preload("Device").
		Preload("Vehicle").
		First(&installation).Error
	if err != nil {
		return nil, err
	}
	return &installation, nil
}

func (r *deviceInstallationRepository) FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]entities.DeviceInstallation, error) {
	var installations []entities.DeviceInstallation
	err := r.db.WithContext(ctx).
		Joins("JOIN vehicles ON vehicles.id = device_installations.vehicle_id").
		Where("vehicles.user_id = ?", userID).
		Scopes(entities.ActiveInstallation).
		Preload("Device").
		Preload("Vehicle").
		Preload("Vehicle.User").
		Preload("Vehicle.Model").
		Preload("Vehicle.Model.Make").
		Find(&installations).Error
	return installations, err
}

// FindAllByCreatorUserID retorna instalaciones activas creadas por un usuario (installer/admin).
func (r *deviceInstallationRepository) FindAllByCreatorUserID(ctx context.Context, userID uuid.UUID) ([]entities.DeviceInstallation, error) {
	var installations []entities.DeviceInstallation
	err := r.db.WithContext(ctx).
		Where("user_creation_id = ?", userID).
		Scopes(entities.ActiveInstallation).
		Order("installed_at desc").
		Preload("Device").
		Preload("Vehicle").
		Preload("Vehicle.User").
		Preload("Vehicle.Model").
		Preload("Vehicle.Model.Make").
		Find(&installations).Error
	return installations, err
}

func (r *deviceInstallationRepository) FindDeviceByIMEI(ctx context.Context, imei string) (*entities.Device, error) {
	var device entities.Device
	err := r.db.WithContext(ctx).Where("imei = ?", imei).First(&device).Error
	if err != nil {
		return nil, err
	}
	return &device, nil
}

func (r *deviceInstallationRepository) FindVehicleByChassis(ctx context.Context, chassis string) (*entities.Vehicle, error) {
	var vehicle entities.Vehicle
	err := r.db.WithContext(ctx).Where("chassis = ?", chassis).First(&vehicle).Error
	if err != nil {
		return nil, err
	}
	return &vehicle, nil
}

func (r *deviceInstallationRepository) FindUserByID(ctx context.Context, id uuid.UUID) (*entities.User, error) {
	var user entities.User
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *deviceInstallationRepository) FindVehicleByID(ctx context.Context, id uuid.UUID) (*entities.Vehicle, error) {
	var vehicle entities.Vehicle
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&vehicle).Error; err != nil {
		return nil, err
	}
	return &vehicle, nil
}

func (r *deviceInstallationRepository) FindUsersByIDs(ctx context.Context, ids []uuid.UUID) ([]entities.User, error) {
	var users []entities.User
	if len(ids) == 0 {
		return users, nil
	}
	err := r.db.WithContext(ctx).Select("id", "name", "role").Where("id IN ?", ids).Find(&users).Error
	return users, err
}

// FindAllActive trae en una sola consulta todas las instalaciones vigentes, la más antigua primero.
func (r *deviceInstallationRepository) FindAllActive(ctx context.Context) ([]entities.DeviceInstallation, error) {
	var installations []entities.DeviceInstallation
	err := r.db.WithContext(ctx).
		Scopes(entities.ActiveInstallation).
		Preload("Vehicle").
		Preload("Vehicle.User").
		Preload("Vehicle.Model").
		Preload("Vehicle.Model.Make").
		Order("installed_at, installation_id").
		Find(&installations).Error
	return installations, err
}

// FindHistory trae todas las instalaciones de un dispositivo o de un vehículo, la más reciente primero.
func (r *deviceInstallationRepository) FindHistory(ctx context.Context, imei string, vehicleID *uuid.UUID) ([]entities.DeviceInstallation, error) {
	query := r.db.WithContext(ctx).Model(&entities.DeviceInstallation{})
	if vehicleID != nil {
		query = query.Where("vehicle_id = ?", *vehicleID)
	} else {
		query = query.Where("imei = ?", imei)
	}

	var installations []entities.DeviceInstallation
	err := query.
		Preload("Vehicle").
		Preload("Vehicle.Model").
		Preload("Vehicle.Model.Make").
		Preload("UserCreation").
		Order("installed_at DESC").
		Limit(maxHistoryRows).
		Find(&installations).Error
	return installations, err
}
