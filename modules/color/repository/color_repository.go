package repository

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

type ColorRepository interface {
	Create(ctx context.Context, color *entities.Color) error
	FindAll(ctx context.Context) ([]entities.Color, error)
	FindByID(ctx context.Context, id uuid.UUID) (entities.Color, error)
	Update(ctx context.Context, color *entities.Color) error
	ChangeStatus(ctx context.Context, id uuid.UUID) error
	FindByModel(ctx context.Context, modelID uuid.UUID) ([]entities.Color, error)
	ReplaceModelColors(ctx context.Context, modelID uuid.UUID, colorIDs []uuid.UUID) error
}

type colorRepository struct {
	db *gorm.DB
}

func NewColorRepository(injector *do.Injector) (ColorRepository, error) {
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	return &colorRepository{db: db}, nil
}

func (r *colorRepository) Create(ctx context.Context, color *entities.Color) error {
	return r.db.WithContext(ctx).Create(color).Error
}

func (r *colorRepository) FindAll(ctx context.Context) ([]entities.Color, error) {
	var colors []entities.Color
	err := r.db.WithContext(ctx).Where("status = ?", true).Order("name").Find(&colors).Error
	return colors, err
}

func (r *colorRepository) FindByID(ctx context.Context, id uuid.UUID) (entities.Color, error) {
	var color entities.Color
	err := r.db.WithContext(ctx).Where("status = ?", true).First(&color, id).Error
	return color, err
}

func (r *colorRepository) Update(ctx context.Context, color *entities.Color) error {
	return r.db.WithContext(ctx).
		Model(color).
		Select("name", "hex", "updated_at").
		Updates(color).Error
}

func (r *colorRepository) ChangeStatus(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Exec("UPDATE colors SET status = NOT status WHERE id = ?", id).Error
}

func (r *colorRepository) FindByModel(ctx context.Context, modelID uuid.UUID) ([]entities.Color, error) {
	var colors []entities.Color
	err := r.db.WithContext(ctx).
		Joins("JOIN model_colors ON model_colors.color_id = colors.id").
		Where("model_colors.model_id = ? AND colors.status = ?", modelID, true).
		Order("colors.name").
		Find(&colors).Error
	return colors, err
}

func (r *colorRepository) ReplaceModelColors(ctx context.Context, modelID uuid.UUID, colorIDs []uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("model_id = ?", modelID).Delete(&entities.ModelColor{}).Error; err != nil {
			return err
		}
		if len(colorIDs) == 0 {
			return nil
		}
		links := make([]entities.ModelColor, 0, len(colorIDs))
		for _, colorID := range colorIDs {
			links = append(links, entities.ModelColor{ModelID: modelID, ColorID: colorID})
		}
		return tx.Create(&links).Error
	})
}
