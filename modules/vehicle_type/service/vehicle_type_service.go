package service

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_type/cache"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_type/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_type/repository"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/google/uuid"
	"github.com/samber/do"
)

type VehicleTypeService interface {
	Create(ctx context.Context, req dto.VehicleTypeCreateRequest) (dto.VehicleTypeResponse, error)
	Update(ctx context.Context, req dto.VehicleTypeUpdateRequest) (dto.VehicleTypeResponse, error)
	ChangeStatus(ctx context.Context, id uuid.UUID) error
	FindAll(ctx context.Context) ([]dto.VehicleTypeResponse, error)
	FindByID(ctx context.Context, id uuid.UUID) (dto.VehicleTypeResponse, error)
	FindByCode(ctx context.Context, code string) (dto.VehicleTypeResponse, error)
}

type vehicleTypeService struct {
	repo    repository.VehicleTypeRepository
	catalog *cache.Catalog
}

func NewVehicleTypeService(injector *do.Injector) (VehicleTypeService, error) {
	repo := do.MustInvoke[repository.VehicleTypeRepository](injector)

	var store cache.Store
	if redis, err := do.InvokeNamed[redisProvider.RedisService](injector, "Redis"); err == nil && redis != nil {
		store = cache.NewRedisStore(redis)
	}
	return NewVehicleTypeServiceWith(repo, cache.NewCatalog(store)), nil
}

// NewVehicleTypeServiceWith arma el servicio con sus dependencias explícitas; un Catalog sin almacén no cachea.
func NewVehicleTypeServiceWith(repo repository.VehicleTypeRepository, catalog *cache.Catalog) VehicleTypeService {
	return &vehicleTypeService{repo: repo, catalog: catalog}
}

func (s *vehicleTypeService) Create(ctx context.Context, req dto.VehicleTypeCreateRequest) (dto.VehicleTypeResponse, error) {
	changes, err := parseFieldChanges(req.IconWeb, req.IconMobile, req.Color)
	if err != nil {
		return dto.VehicleTypeResponse{}, err
	}

	vehicleType := entities.VehicleType{TypeName: req.TypeName, Code: req.Code, Color: DefaultColor}
	changes.apply(&vehicleType)

	if err := s.repo.Create(ctx, &vehicleType); err != nil {
		return dto.VehicleTypeResponse{}, err
	}
	s.catalog.Invalidate(ctx)
	return toResponse(vehicleType), nil
}

func (s *vehicleTypeService) Update(ctx context.Context, req dto.VehicleTypeUpdateRequest) (dto.VehicleTypeResponse, error) {
	changes, err := parseFieldChanges(req.IconWeb, req.IconMobile, req.Color)
	if err != nil {
		return dto.VehicleTypeResponse{}, err
	}

	vehicleType, err := s.repo.FindByID(ctx, req.ID)
	if err != nil {
		return dto.VehicleTypeResponse{}, err
	}
	if req.TypeName != "" {
		vehicleType.TypeName = req.TypeName
	}
	if req.Code != nil {
		vehicleType.Code = req.Code
	}
	changes.apply(&vehicleType)

	if err := s.repo.Update(ctx, &vehicleType); err != nil {
		return dto.VehicleTypeResponse{}, err
	}
	s.catalog.Invalidate(ctx)
	return toResponse(vehicleType), nil
}

func (s *vehicleTypeService) ChangeStatus(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.ChangeStatus(ctx, id); err != nil {
		return err
	}
	s.catalog.Invalidate(ctx)
	return nil
}

func (s *vehicleTypeService) FindAll(ctx context.Context) ([]dto.VehicleTypeResponse, error) {
	return s.catalog.List(ctx, s.loadAll)
}

func (s *vehicleTypeService) loadAll(ctx context.Context) ([]dto.VehicleTypeResponse, error) {
	vehicleTypes, err := s.repo.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	responses := make([]dto.VehicleTypeResponse, 0, len(vehicleTypes))
	for _, vehicleType := range vehicleTypes {
		responses = append(responses, toResponse(vehicleType))
	}
	return responses, nil
}

func (s *vehicleTypeService) FindByID(ctx context.Context, id uuid.UUID) (dto.VehicleTypeResponse, error) {
	if items, err := s.FindAll(ctx); err == nil {
		for _, item := range items {
			if item.ID == id {
				return item, nil
			}
		}
	}
	// No está en la lista activa: la base responde con el error que corresponde.
	vehicleType, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return dto.VehicleTypeResponse{}, err
	}
	return toResponse(vehicleType), nil
}

func (s *vehicleTypeService) FindByCode(ctx context.Context, code string) (dto.VehicleTypeResponse, error) {
	if items, err := s.FindAll(ctx); err == nil {
		for _, item := range items {
			if item.Code != nil && *item.Code == code {
				return item, nil
			}
		}
	}
	vehicleType, err := s.repo.FindByCode(ctx, code)
	if err != nil {
		return dto.VehicleTypeResponse{}, err
	}
	return toResponse(vehicleType), nil
}
