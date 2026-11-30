package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"gorm.io/gorm"
)

type RefreshTokenRepository interface {
	Create(ctx context.Context, tx *gorm.DB, token entities.RefreshToken) (entities.RefreshToken, error)
	FindByToken(ctx context.Context, tx *gorm.DB, token string) (entities.RefreshToken, error)
	DeleteByUserID(ctx context.Context, tx *gorm.DB, userID string) error
	DeleteByToken(ctx context.Context, tx *gorm.DB, token string) error
	DeleteExpired(ctx context.Context, tx *gorm.DB) error
	SessionSummary(ctx context.Context, tx *gorm.DB, userID string) (SessionSummary, error)
	DeleteOthers(ctx context.Context, tx *gorm.DB, userID string, keepToken string) error
}

// SessionSummary resume las sesiones abiertas de un usuario: cada refresh token vigente es una sesión.
type SessionSummary struct {
	ActiveSessions int64
	LastLoginAt    *time.Time
}

type refreshTokenRepository struct {
	db *gorm.DB
}

func NewRefreshTokenRepository(db *gorm.DB) RefreshTokenRepository {
	return &refreshTokenRepository{
		db: db,
	}
}

func (r *refreshTokenRepository) Create(
	ctx context.Context,
	tx *gorm.DB,
	token entities.RefreshToken,
) (entities.RefreshToken, error) {
	if tx == nil {
		tx = r.db
	}

	if err := tx.WithContext(ctx).Create(&token).Error; err != nil {
		return entities.RefreshToken{}, err
	}

	return token, nil
}

func (r *refreshTokenRepository) FindByToken(ctx context.Context, tx *gorm.DB, token string) (
	entities.RefreshToken,
	error,
) {
	if tx == nil {
		tx = r.db
	}

	var refreshToken entities.RefreshToken
	if err := tx.WithContext(ctx).Where("token = ? AND expires_at > ?", token, time.Now()).Preload("User").Take(&refreshToken).Error; err != nil {
		return entities.RefreshToken{}, err
	}

	return refreshToken, nil
}

func (r *refreshTokenRepository) DeleteByUserID(ctx context.Context, tx *gorm.DB, userID string) error {
	if tx == nil {
		tx = r.db
	}

	if err := tx.WithContext(ctx).Where("user_id = ?", userID).Delete(&entities.RefreshToken{}).Error; err != nil {
		return err
	}

	return nil
}

func (r *refreshTokenRepository) DeleteByToken(ctx context.Context, tx *gorm.DB, token string) error {
	if tx == nil {
		tx = r.db
	}

	if err := tx.WithContext(ctx).Where("token = ?", token).Delete(&entities.RefreshToken{}).Error; err != nil {
		return err
	}

	return nil
}

func (r *refreshTokenRepository) DeleteExpired(ctx context.Context, tx *gorm.DB) error {
	if tx == nil {
		tx = r.db
	}

	if err := tx.WithContext(ctx).Where("expires_at < ?", time.Now()).Delete(&entities.RefreshToken{}).Error; err != nil {
		return err
	}

	return nil
}

func (r *refreshTokenRepository) SessionSummary(ctx context.Context, tx *gorm.DB, userID string) (SessionSummary, error) {
	if tx == nil {
		tx = r.db
	}

	var summary SessionSummary
	active := tx.WithContext(ctx).Model(&entities.RefreshToken{}).Where("user_id = ? AND expires_at > ?", userID, time.Now())
	if err := active.Count(&summary.ActiveSessions).Error; err != nil {
		return SessionSummary{}, err
	}

	var lastLogin sql.NullTime
	if err := active.Select("MAX(created_at)").Scan(&lastLogin).Error; err != nil {
		return SessionSummary{}, err
	}
	if lastLogin.Valid {
		summary.LastLoginAt = &lastLogin.Time
	}
	return summary, nil
}

func (r *refreshTokenRepository) DeleteOthers(ctx context.Context, tx *gorm.DB, userID string, keepToken string) error {
	if tx == nil {
		tx = r.db
	}

	return tx.WithContext(ctx).Where("user_id = ? AND token <> ?", userID, keepToken).Delete(&entities.RefreshToken{}).Error
}
