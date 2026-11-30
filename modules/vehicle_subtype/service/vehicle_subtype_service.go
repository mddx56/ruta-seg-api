package service

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_subtype/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_subtype/repository"
	"github.com/google/uuid"
	"github.com/samber/do"
)

type VehicleSubtypeService interface {
	Create(ctx context.Context, req dto.VehicleSubtypeCreateRequest) (dto.VehicleSubtypeResponse, error)
	FindByVehicleType(ctx context.Context, vehicleTypeID *uuid.UUID) ([]dto.VehicleSubtypeResponse, error)
	Update(ctx context.Context, req dto.VehicleSubtypeUpdateRequest) (dto.VehicleSubtypeResponse, error)
	ChangeStatus(ctx context.Context, id uuid.UUID) error
}

type vehicleSubtypeService struct {
	repo repository.VehicleSubtypeRepository
}

func NewVehicleSubtypeService(injector *do.Injector) (VehicleSubtypeService, error) {
	repo := do.MustInvoke[repository.VehicleSubtypeRepository](injector)
	return &vehicleSubtypeService{repo: repo}, nil
}

func toResponse(subtype entities.VehicleSubtype) dto.VehicleSubtypeResponse {
	return dto.VehicleSubtypeResponse{ID: subtype.ID, Name: subtype.Name, VehicleTypeID: subtype.VehicleTypeID}
}

func (s *vehicleSubtypeService) Create(ctx context.Context, req dto.VehicleSubtypeCreateRequest) (dto.VehicleSubtypeResponse, error) {
	subtype := entities.VehicleSubtype{Name: req.Name, VehicleTypeID: req.VehicleTypeID}
	if err := s.repo.Create(ctx, &subtype); err != nil {
		return dto.VehicleSubtypeResponse{}, err
	}
	return toResponse(subtype), nil
}

func (s *vehicleSubtypeService) Update(ctx context.Context, req dto.VehicleSubtypeUpdateRequest) (dto.VehicleSubtypeResponse, error) {
	subtype, err := s.repo.FindByID(ctx, req.ID)
	if err != nil {
		return dto.VehicleSubtypeResponse{}, err
	}
	if req.Name != "" {
		subtype.Name = req.Name
	}
	if req.VehicleTypeID != uuid.Nil {
		subtype.VehicleTypeID = req.VehicleTypeID
	}
	if err := s.repo.Update(ctx, &subtype); err != nil {
		return dto.VehicleSubtypeResponse{}, err
	}
	return toResponse(subtype), nil
}

func (s *vehicleSubtypeService) ChangeStatus(ctx context.Context, id uuid.UUID) error {
	return s.repo.ChangeStatus(ctx, id)
}

func (s *vehicleSubtypeService) FindByVehicleType(ctx context.Context, vehicleTypeID *uuid.UUID) ([]dto.VehicleSubtypeResponse, error) {
	subtypes, err := s.repo.FindByVehicleType(ctx, vehicleTypeID)
	if err != nil {
		return nil, err
	}
	responses := make([]dto.VehicleSubtypeResponse, 0, len(subtypes))
	for _, subtype := range subtypes {
		responses = append(responses, toResponse(subtype))
	}
	return responses, nil
}
