package repository

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/model/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

type ModelRepository interface {
	Create(ctx context.Context, model *entities.Model) error
	Update(ctx context.Context, model *entities.Model) error
	ChangeStatus(ctx context.Context, id uuid.UUID) error
	FindAll(ctx context.Context, filter dto.ModelFilter) ([]entities.Model, error)
	FindByID(ctx context.Context, id uuid.UUID) (entities.Model, error)
	FindByNameAndMakeID(ctx context.Context, name string, makeID uuid.UUID) (entities.Model, error)
}

type modelRepository struct {
	db *gorm.DB
}

func NewModelRepository(injector *do.Injector) (ModelRepository, error) {
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	return &modelRepository{
		db: db,
	}, nil
}

func (r *modelRepository) Create(ctx context.Context, model *entities.Model) error {
	return r.db.WithContext(ctx).Create(model).Error
}

func (r *modelRepository) Update(ctx context.Context, model *entities.Model) error {
	// Use Select to explicitly specify which fields to update
	// This prevents GORM from trying to update preloaded associations
	return r.db.WithContext(ctx).
		Model(model).
		Select("model_name", "vehicle_type_id", "make_id", "subtype_id", "engine_cc", "updated_at").
		Updates(model).Error
}

func (r  *modelRepository) ChangeStatus(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Exec("UPDATE models SET status = NOT status WHERE id = ?", id).Error
}

func (r *modelRepository) FindAll(ctx context.Context, filter dto.ModelFilter) ([]entities.Model, error) {
	query := r.db.WithContext(ctx).
		Preload("VehicleType").
		Preload("Make").
		Preload("Subtype").
		Where("status = ?", true).
		Order("model_name")
	if filter.VehicleTypeID != nil {
		query = query.Where("vehicle_type_id = ?", *filter.VehicleTypeID)
	}
	if filter.MakeID != nil {
		query = query.Where("make_id = ?", *filter.MakeID)
	}
	var models []entities.Model
	err := query.Find(&models).Error
	return models, err
}

func (r *modelRepository) FindByID(ctx context.Context, id uuid.UUID) (entities.Model, error) {
	var model entities.Model
	err := r.db.WithContext(ctx).
		Preload("VehicleType").
		Preload("Make").
		Where("status = ?", true).
		First(&model, id).Error
	return model, err
}

func (r *modelRepository) FindByNameAndMakeID(ctx context.Context, name string, makeID uuid.UUID) (entities.Model, error) {
	var model entities.Model
	err := r.db.WithContext(ctx).
		Preload("VehicleType").
		Preload("Make").
		Where("status = ? AND make_id = ? AND model_name = ?", true, makeID, name).
		First(&model).Error
	return model, err
}
