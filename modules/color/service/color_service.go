package service

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/color/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/color/repository"
	"github.com/google/uuid"
	"github.com/samber/do"
)

type ColorService interface {
	Create(ctx context.Context, req dto.ColorCreateRequest) (dto.ColorResponse, error)
	FindAll(ctx context.Context) ([]dto.ColorResponse, error)
	Update(ctx context.Context, req dto.ColorUpdateRequest) (dto.ColorResponse, error)
	ChangeStatus(ctx context.Context, id uuid.UUID) error
	FindByModel(ctx context.Context, modelID uuid.UUID) (dto.ModelColorsResponse, error)
	SetModelColors(ctx context.Context, modelID uuid.UUID, colorIDs []uuid.UUID) error
}

type colorService struct {
	repo repository.ColorRepository
}

func NewColorService(injector *do.Injector) (ColorService, error) {
	repo := do.MustInvoke[repository.ColorRepository](injector)
	return &colorService{repo: repo}, nil
}

func toResponses(colors []entities.Color) []dto.ColorResponse {
	responses := make([]dto.ColorResponse, 0, len(colors))
	for _, color := range colors {
		responses = append(responses, dto.ColorResponse{ID: color.ID, Name: color.Name, Hex: color.Hex})
	}
	return responses
}

func (s *colorService) Create(ctx context.Context, req dto.ColorCreateRequest) (dto.ColorResponse, error) {
	color := entities.Color{Name: req.Name, Hex: req.Hex}
	if err := s.repo.Create(ctx, &color); err != nil {
		return dto.ColorResponse{}, err
	}
	return dto.ColorResponse{ID: color.ID, Name: color.Name, Hex: color.Hex}, nil
}

func (s *colorService) Update(ctx context.Context, req dto.ColorUpdateRequest) (dto.ColorResponse, error) {
	color, err := s.repo.FindByID(ctx, req.ID)
	if err != nil {
		return dto.ColorResponse{}, err
	}
	if req.Name != "" {
		color.Name = req.Name
	}
	if req.Hex != nil {
		color.Hex = req.Hex
	}
	if err := s.repo.Update(ctx, &color); err != nil {
		return dto.ColorResponse{}, err
	}
	return dto.ColorResponse{ID: color.ID, Name: color.Name, Hex: color.Hex}, nil
}

func (s *colorService) ChangeStatus(ctx context.Context, id uuid.UUID) error {
	return s.repo.ChangeStatus(ctx, id)
}

func (s *colorService) FindAll(ctx context.Context) ([]dto.ColorResponse, error) {
	colors, err := s.repo.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	return toResponses(colors), nil
}

// FindByModel devuelve los colores del modelo; si aún no tiene ninguno cargado, el catálogo completo.
func (s *colorService) FindByModel(ctx context.Context, modelID uuid.UUID) (dto.ModelColorsResponse, error) {
	colors, err := s.repo.FindByModel(ctx, modelID)
	if err != nil {
		return dto.ModelColorsResponse{}, err
	}
	if len(colors) > 0 {
		return dto.ModelColorsResponse{Restricted: true, Colors: toResponses(colors)}, nil
	}

	all, err := s.repo.FindAll(ctx)
	if err != nil {
		return dto.ModelColorsResponse{}, err
	}
	return dto.ModelColorsResponse{Restricted: false, Colors: toResponses(all)}, nil
}

func (s *colorService) SetModelColors(ctx context.Context, modelID uuid.UUID, colorIDs []uuid.UUID) error {
	return s.repo.ReplaceModelColors(ctx, modelID, colorIDs)
}
