package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	auditService "github.com/Caknoooo/go-gin-clean-starter/modules/audit/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle/repository"
	vehicleService "github.com/Caknoooo/go-gin-clean-starter/modules/vehicle/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_photo/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/r2"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

const (
	MaxPhotosPerVehicle = 3
	MaxPhotoBytes       = 500 * 1024
	MaxThumbBytes       = 100 * 1024
)

var (
	ErrStorageNotConfigured = errors.New("El almacenamiento de fotos no está configurado.")
	ErrInvalidContentType   = errors.New("Solo se permiten fotos en formato WebP, JPG o PNG.")
	ErrPhotoTooBig          = errors.New("La foto pesa demasiado. Debe ser de máximo 500 KB.")
	ErrThumbTooBig          = errors.New("La miniatura pesa demasiado. Debe ser de máximo 100 KB.")
	ErrTooManyPhotos        = errors.New("Cada vehículo puede tener hasta 3 fotos.")
	ErrInvalidKey           = errors.New("La foto enviada no es válida.")
	ErrPhotoNotFound        = errors.New("No encontramos esa foto.")
)

var extensionByType = map[string]string{
	"image/webp": ".webp",
	"image/jpeg": ".jpg",
	"image/png":  ".png",
}

type VehiclePhotoService interface {
	UploadURLs(ctx context.Context, who actor.Actor, vehicleID uuid.UUID, req dto.UploadURLRequest) (dto.UploadURLResponse, error)
	Register(ctx context.Context, who actor.Actor, vehicleID uuid.UUID, req dto.RegisterPhotoRequest) (dto.PhotoResponse, error)
	List(ctx context.Context, who actor.Actor, vehicleID uuid.UUID) ([]dto.PhotoResponse, error)
	SetPrimary(ctx context.Context, who actor.Actor, vehicleID, photoID uuid.UUID) error
	Delete(ctx context.Context, who actor.Actor, vehicleID, photoID uuid.UUID) error
}

type vehiclePhotoService struct {
	db       *gorm.DB
	vehicles repository.VehicleRepository
	audit    auditService.ChangeLogService
	storage  r2.Config
	now      func() time.Time
}

func NewVehiclePhotoService(injector *do.Injector) (VehiclePhotoService, error) {
	return &vehiclePhotoService{
		db:       do.MustInvokeNamed[*gorm.DB](injector, constants.DB),
		vehicles: do.MustInvoke[repository.VehicleRepository](injector),
		audit:    do.MustInvoke[auditService.ChangeLogService](injector),
		storage:  r2.ConfigFromEnv(),
		now:      time.Now,
	}, nil
}

func (s *vehiclePhotoService) accessibleVehicle(ctx context.Context, who actor.Actor, vehicleID uuid.UUID) (entities.Vehicle, error) {
	vehicle, err := s.vehicles.FindByID(ctx, vehicleID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entities.Vehicle{}, vehicleService.ErrVehicleNotFound
		}
		return entities.Vehicle{}, err
	}
	if !who.CanAccess(vehicle.UserID) {
		return entities.Vehicle{}, vehicleService.ErrVehicleNotFound
	}
	return vehicle, nil
}

func (s *vehiclePhotoService) countPhotos(ctx context.Context, tx *gorm.DB, vehicleID uuid.UUID) (int64, error) {
	var total int64
	err := tx.WithContext(ctx).Model(&entities.VehiclePhoto{}).
		Where("vehicle_id = ? AND status = ?", vehicleID, true).Count(&total).Error
	return total, err
}

func (s *vehiclePhotoService) keyPrefix(ctx context.Context, vehicleID uuid.UUID) (string, error) {
	tenantID, ok := tenant.FromContext(ctx)
	if !ok {
		return "", tenant.ErrMissingTenant
	}
	return fmt.Sprintf("%s/%s/", tenantID, vehicleID), nil
}

func (s *vehiclePhotoService) UploadURLs(ctx context.Context, who actor.Actor, vehicleID uuid.UUID, req dto.UploadURLRequest) (dto.UploadURLResponse, error) {
	if !s.storage.Enabled() {
		return dto.UploadURLResponse{}, ErrStorageNotConfigured
	}
	extension, allowed := extensionByType[req.ContentType]
	switch {
	case !allowed:
		return dto.UploadURLResponse{}, ErrInvalidContentType
	case req.Size > MaxPhotoBytes:
		return dto.UploadURLResponse{}, ErrPhotoTooBig
	case req.ThumbSize > MaxThumbBytes:
		return dto.UploadURLResponse{}, ErrThumbTooBig
	}
	if _, err := s.accessibleVehicle(ctx, who, vehicleID); err != nil {
		return dto.UploadURLResponse{}, err
	}
	if total, err := s.countPhotos(ctx, s.db, vehicleID); err != nil {
		return dto.UploadURLResponse{}, err
	} else if total >= MaxPhotosPerVehicle {
		return dto.UploadURLResponse{}, ErrTooManyPhotos
	}

	prefix, err := s.keyPrefix(ctx, vehicleID)
	if err != nil {
		return dto.UploadURLResponse{}, err
	}
	name := uuid.NewString()
	photoKey, thumbKey := prefix+name+extension, prefix+name+"_t"+extension
	now := s.now()

	return dto.UploadURLResponse{
		Photo: dto.SignedUpload{Key: photoKey, UploadURL: s.storage.PresignPut(photoKey, req.ContentType, req.Size, now)},
		Thumb: dto.SignedUpload{Key: thumbKey, UploadURL: s.storage.PresignPut(thumbKey, req.ContentType, req.ThumbSize, now)},
	}, nil
}

func (s *vehiclePhotoService) toResponse(photo entities.VehiclePhoto) dto.PhotoResponse {
	return dto.PhotoResponse{
		ID:        photo.ID,
		URL:       s.storage.PublicURLFor(photo.Key),
		ThumbURL:  s.storage.PublicURLFor(photo.ThumbKey),
		IsPrimary: photo.IsPrimary,
		CreatedAt: photo.CreatedAt,
	}
}

// syncPrimary deja vehicles.photo_url apuntando a la miniatura de la foto principal, que es lo que leen los demás módulos.
func (s *vehiclePhotoService) syncPrimary(ctx context.Context, tx *gorm.DB, vehicleID uuid.UUID) error {
	var primary entities.VehiclePhoto
	err := tx.WithContext(ctx).Where("vehicle_id = ? AND status = ? AND is_primary = ?", vehicleID, true, true).First(&primary).Error
	var url *string
	switch {
	case err == nil:
		value := s.storage.PublicURLFor(primary.ThumbKey)
		url = &value
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return err
	}
	return tx.WithContext(ctx).Model(&entities.Vehicle{}).Where("id = ?", vehicleID).Update("photo_url", url).Error
}

func (s *vehiclePhotoService) Register(ctx context.Context, who actor.Actor, vehicleID uuid.UUID, req dto.RegisterPhotoRequest) (dto.PhotoResponse, error) {
	if !s.storage.Enabled() {
		return dto.PhotoResponse{}, ErrStorageNotConfigured
	}
	if _, err := s.accessibleVehicle(ctx, who, vehicleID); err != nil {
		return dto.PhotoResponse{}, err
	}
	prefix, err := s.keyPrefix(ctx, vehicleID)
	if err != nil {
		return dto.PhotoResponse{}, err
	}
	for _, key := range []string{req.Key, req.ThumbKey} {
		if !strings.HasPrefix(key, prefix) || strings.Contains(key, "..") || strings.Contains(key[len(prefix):], "/") {
			return dto.PhotoResponse{}, ErrInvalidKey
		}
	}

	photo := entities.VehiclePhoto{VehicleID: vehicleID, Key: req.Key, ThumbKey: req.ThumbKey, CreatedByID: who.ID()}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		existing, err := s.countPhotos(ctx, tx, vehicleID)
		if err != nil {
			return err
		}
		if existing >= MaxPhotosPerVehicle {
			return ErrTooManyPhotos
		}
		photo.IsPrimary = existing == 0
		if err := tx.Create(&photo).Error; err != nil {
			return err
		}
		return s.syncPrimary(ctx, tx, vehicleID)
	})
	if err != nil {
		return dto.PhotoResponse{}, err
	}

	s.audit.Record(ctx, auditService.Entry{
		Actor: who, Entity: auditService.EntityVehicle, EntityID: vehicleID,
		Action: entities.AuditActionPhotoAdd, After: map[string]any{"photo_id": photo.ID.String()},
	})
	return s.toResponse(photo), nil
}

func (s *vehiclePhotoService) List(ctx context.Context, who actor.Actor, vehicleID uuid.UUID) ([]dto.PhotoResponse, error) {
	if _, err := s.accessibleVehicle(ctx, who, vehicleID); err != nil {
		return nil, err
	}
	var photos []entities.VehiclePhoto
	if err := s.db.WithContext(ctx).
		Where("vehicle_id = ? AND status = ?", vehicleID, true).
		Order("is_primary DESC, created_at ASC").
		Find(&photos).Error; err != nil {
		return nil, err
	}
	responses := make([]dto.PhotoResponse, 0, len(photos))
	for _, photo := range photos {
		responses = append(responses, s.toResponse(photo))
	}
	return responses, nil
}

func (s *vehiclePhotoService) findPhoto(ctx context.Context, tx *gorm.DB, vehicleID, photoID uuid.UUID) (entities.VehiclePhoto, error) {
	var photo entities.VehiclePhoto
	err := tx.WithContext(ctx).Where("id = ? AND vehicle_id = ? AND status = ?", photoID, vehicleID, true).First(&photo).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return photo, ErrPhotoNotFound
	}
	return photo, err
}

func (s *vehiclePhotoService) SetPrimary(ctx context.Context, who actor.Actor, vehicleID, photoID uuid.UUID) error {
	if _, err := s.accessibleVehicle(ctx, who, vehicleID); err != nil {
		return err
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := s.findPhoto(ctx, tx, vehicleID, photoID); err != nil {
			return err
		}
		if err := tx.Model(&entities.VehiclePhoto{}).Where("vehicle_id = ?", vehicleID).Update("is_primary", false).Error; err != nil {
			return err
		}
		if err := tx.Model(&entities.VehiclePhoto{}).Where("id = ?", photoID).Update("is_primary", true).Error; err != nil {
			return err
		}
		return s.syncPrimary(ctx, tx, vehicleID)
	})
	if err != nil {
		return err
	}
	s.audit.Record(ctx, auditService.Entry{
		Actor: who, Entity: auditService.EntityVehicle, EntityID: vehicleID,
		Action: entities.AuditActionPhotoPrimary, After: map[string]any{"photo_id": photoID.String()},
	})
	return nil
}

func (s *vehiclePhotoService) Delete(ctx context.Context, who actor.Actor, vehicleID, photoID uuid.UUID) error {
	if _, err := s.accessibleVehicle(ctx, who, vehicleID); err != nil {
		return err
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		photo, err := s.findPhoto(ctx, tx, vehicleID, photoID)
		if err != nil {
			return err
		}
		if err := tx.Model(&entities.VehiclePhoto{}).Where("id = ?", photoID).
			Updates(map[string]any{"status": false, "is_primary": false}).Error; err != nil {
			return err
		}
		if photo.IsPrimary {
			var next entities.VehiclePhoto
			found := tx.WithContext(ctx).Where("vehicle_id = ? AND status = ?", vehicleID, true).Order("created_at ASC").First(&next)
			if found.Error == nil {
				if err := tx.Model(&entities.VehiclePhoto{}).Where("id = ?", next.ID).Update("is_primary", true).Error; err != nil {
					return err
				}
			} else if !errors.Is(found.Error, gorm.ErrRecordNotFound) {
				return found.Error
			}
		}
		return s.syncPrimary(ctx, tx, vehicleID)
	})
	if err != nil {
		return err
	}
	s.audit.Record(ctx, auditService.Entry{
		Actor: who, Entity: auditService.EntityVehicle, EntityID: vehicleID,
		Action: entities.AuditActionPhotoDelete, After: map[string]any{"photo_id": photoID.String()},
	})
	return nil
}
