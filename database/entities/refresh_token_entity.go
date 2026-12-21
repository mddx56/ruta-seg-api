package entities

import (
	"time"

	"github.com/google/uuid"
)

type RefreshToken struct {
	ID        uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	UserID    uuid.UUID `gorm:"type:uuid;not null" json:"user_id"`
	Token     string    `gorm:"type:varchar(255);not null;uniqueIndex" json:"token"`
	ExpiresAt time.Time `gorm:"type:timestamp with time zone;not null" json:"expires_at"`
	Client    string    `gorm:"type:varchar(20);not null;default:web" json:"client"`
	User      User      `gorm:"foreignKey:UserID" json:"-"`

	Timestamp
}
