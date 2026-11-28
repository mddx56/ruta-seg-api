package entities

import (
	"time"

	"github.com/google/uuid"
)

type IamScope string

const (
	IamScopeOwn    IamScope = "own"
	IamScopeGroup  IamScope = "group"
	IamScopeTenant IamScope = "tenant"
)

// IamRolePermission concede un permiso a un rol con un alcance (sobre qué datos).
type IamRolePermission struct {
	RoleID uuid.UUID `gorm:"type:uuid;primaryKey" json:"role_id"`
	Role   *IamRole  `gorm:"foreignKey:RoleID;constraint:OnDelete:CASCADE;" json:"-"`

	PermissionCode string         `gorm:"type:varchar(160);primaryKey" json:"permission_code"`
	Permission     *IamPermission `gorm:"foreignKey:PermissionCode;references:Code" json:"permission,omitempty"`

	Scope IamScope `gorm:"type:varchar(10);not null;default:'tenant'" json:"scope"`

	CreatedAt time.Time `gorm:"type:timestamp with time zone" json:"created_at"`
}

func (IamRolePermission) TableName() string {
	return "iam.role_permissions"
}
