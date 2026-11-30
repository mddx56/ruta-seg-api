package repository

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

type VehicleSubtypeRepository interface {
	Create(ctx context.Context, subtype *entities.VehicleSubtype) error
	FindByVehicleType(ctx context.Context, vehicleTypeID *uuid.UUID) ([]entities.VehicleSubtype, error)
	FindByID(ctx context.Context, id uuid.UUID) (entities.VehicleSubtype, error)
	Update(ctx context.Context, subtype *entities.VehicleSubtype) error
	ChangeStatus(ctx context.Context, id uuid.UUID) error
}

type vehicleSubtypeRepository struct {
	db *gorm.DB
}

func NewVehicleSubtypeRepository(injector *do.Injector) (VehicleSubtypeRepository, error) {
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	return &vehicleSubtypeRepository{db: db}, nil
}

func (r *vehicleSubtypeRepository) Create(ctx context.Context, subtype *entities.VehicleSubtype) error {
	return r.db.WithContext(ctx).Create(subtype).Error
}

func (r *vehicleSubtypeRepository) FindByID(ctx context.Context, id uuid.UUID) (entities.VehicleSubtype, error) {
	var subtype entities.VehicleSubtype
	err := r.db.WithContext(ctx).Where("status = ?", true).First(&subtype, id).Error
	return subtype, err
}

func (r *vehicleSubtypeRepository) Update(ctx context.Context, subtype *entities.VehicleSubtype) error {
	return r.db.WithContext(ctx).
		Model(subtype).
		Select("name", "vehicle_type_id", "updated_at").
		Updates(subtype).Error
}

func (r *vehicleSubtypeRepository) ChangeStatus(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Exec("UPDATE vehicle_subtypes SET status = NOT status WHERE id = ?", id).Error
}

func (r *vehicleSubtypeRepository) FindByVehicleType(ctx context.Context, vehicleTypeID *uuid.UUID) ([]entities.VehicleSubtype, error) {
	query := r.db.WithContext(ctx).Where("status = ?", true).Order("name")
	if vehicleTypeID != nil {
		query = query.Where("vehicle_type_id = ?", *vehicleTypeID)
	}
	var subtypes []entities.VehicleSubtype
	err := query.Find(&subtypes).Error
	return subtypes, err
}
