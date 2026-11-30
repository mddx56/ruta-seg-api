package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	auditService "github.com/Caknoooo/go-gin-clean-starter/modules/audit/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/user_photo/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/r2"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

const (
	MaxAvatarBytes = 300 * 1024
	entityUser     = "user"
)

var (
	ErrStorageNotConfigured = errors.New("El almacenamiento de fotos no está configurado.")
	ErrInvalidContentType   = errors.New("Solo se permiten fotos en formato WebP, JPG o PNG.")
	ErrPhotoTooBig          = errors.New("La foto pesa demasiado. Debe ser de máximo 300 KB.")
	ErrInvalidKey           = errors.New("La foto enviada no es válida.")
)

var extensionByType = map[string]string{
	"image/webp": ".webp",
	"image/jpeg": ".jpg",
	"image/png":  ".png",
}

type UserPhotoService interface {
	UploadURL(ctx context.Context, who actor.Actor, req dto.UploadURLRequest) (dto.UploadURLResponse, error)
	Save(ctx context.Context, who actor.Actor, req dto.SavePhotoRequest) (dto.PhotoResponse, error)
	Remove(ctx context.Context, who actor.Actor) error
}

type userPhotoService struct {
	db      *gorm.DB
	audit   auditService.ChangeLogService
	storage r2.Config
	now     func() time.Time
}

func NewUserPhotoService(injector *do.Injector) (UserPhotoService, error) {
	return &userPhotoService{
		db:      do.MustInvokeNamed[*gorm.DB](injector, constants.DB),
		audit:   do.MustInvoke[auditService.ChangeLogService](injector),
		storage: r2.ConfigFromEnv(),
		now:     time.Now,
	}, nil
}

func (s *userPhotoService) keyPrefix(ctx context.Context, who actor.Actor) (string, error) {
	tenantID, ok := tenant.FromContext(ctx)
	if !ok {
		return "", tenant.ErrMissingTenant
	}
	return fmt.Sprintf("%s/users/%s/", tenantID, who.UserID), nil
}

func (s *userPhotoService) UploadURL(ctx context.Context, who actor.Actor, req dto.UploadURLRequest) (dto.UploadURLResponse, error) {
	if !s.storage.Enabled() {
		return dto.UploadURLResponse{}, ErrStorageNotConfigured
	}
	extension, allowed := extensionByType[req.ContentType]
	switch {
	case !allowed:
		return dto.UploadURLResponse{}, ErrInvalidContentType
	case req.Size > MaxAvatarBytes:
		return dto.UploadURLResponse{}, ErrPhotoTooBig
	}
	prefix, err := s.keyPrefix(ctx, who)
	if err != nil {
		return dto.UploadURLResponse{}, err
	}
	key := prefix + uuid.NewString() + extension
	return dto.UploadURLResponse{Key: key, UploadURL: s.storage.PresignPut(key, req.ContentType, req.Size, s.now())}, nil
}

func (s *userPhotoService) setImage(ctx context.Context, who actor.Actor, imageURL string) (string, error) {
	var previous entities.User
	if err := s.db.WithContext(ctx).Select("id", "image_url").First(&previous, "id = ?", who.UserID).Error; err != nil {
		return "", err
	}
	if err := s.db.WithContext(ctx).Model(&entities.User{}).Where("id = ?", who.UserID).Update("image_url", imageURL).Error; err != nil {
		return "", err
	}
	return previous.ImageUrl, nil
}

func (s *userPhotoService) Save(ctx context.Context, who actor.Actor, req dto.SavePhotoRequest) (dto.PhotoResponse, error) {
	if !s.storage.Enabled() {
		return dto.PhotoResponse{}, ErrStorageNotConfigured
	}
	prefix, err := s.keyPrefix(ctx, who)
	if err != nil {
		return dto.PhotoResponse{}, err
	}
	if !strings.HasPrefix(req.Key, prefix) || strings.Contains(req.Key, "..") || strings.Contains(req.Key[len(prefix):], "/") {
		return dto.PhotoResponse{}, ErrInvalidKey
	}

	imageURL := s.storage.PublicURLFor(req.Key)
	previous, err := s.setImage(ctx, who, imageURL)
	if err != nil {
		return dto.PhotoResponse{}, err
	}
	s.audit.Record(ctx, auditService.Entry{
		Actor: who, Entity: entityUser, EntityID: who.UserID,
		Action: entities.AuditActionUpdate, Before: map[string]any{"image_url": previous}, After: map[string]any{"image_url": imageURL},
	})
	return dto.PhotoResponse{ImageURL: imageURL}, nil
}

func (s *userPhotoService) Remove(ctx context.Context, who actor.Actor) error {
	previous, err := s.setImage(ctx, who, "")
	if err != nil {
		return err
	}
	s.audit.Record(ctx, auditService.Entry{
		Actor: who, Entity: entityUser, EntityID: who.UserID,
		Action: entities.AuditActionUpdate, Before: map[string]any{"image_url": previous}, After: map[string]any{"image_url": ""},
	})
	return nil
}
