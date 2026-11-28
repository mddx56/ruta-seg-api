package entities

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// IamRole es un rol de un tenant. TenantID nulo solo en el rol de plataforma (super_admin) y en las plantillas.
// El código nunca compara nombres de rol: decide por permisos y por las marcas IsPlatform e IsTemplate.
type IamRole struct {
	ID       uuid.UUID  `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	TenantID *uuid.UUID `gorm:"type:uuid;index;uniqueIndex:ux_iam_roles_tenant_code" json:"-"`

	Code        string  `gorm:"type:varchar(50);not null;uniqueIndex:ux_iam_roles_tenant_code" json:"code"`
	Name        string  `gorm:"type:varchar(100);not null" json:"name"`
	Description *string `gorm:"type:text" json:"description,omitempty"`

	// IsPlatform: acceso total a todo (super_admin). Único rol protegido.
	IsPlatform bool `gorm:"not null;default:false" json:"is_platform"`
	// IsTemplate: rol modelo de plataforma; no se asigna a usuarios, solo se copia.
	IsTemplate bool `gorm:"not null;default:false" json:"is_template"`
	// IsDefault: rol que reciben el signup y el login con Google; uno activo por tenant.
	IsDefault bool `gorm:"not null;default:false" json:"is_default"`

	CopiedFromRoleID *uuid.UUID `gorm:"type:uuid" json:"copied_from_role_id,omitempty"`
	CreatedByID      *uuid.UUID `gorm:"type:uuid" json:"created_by_id,omitempty"`

	Permissions []IamRolePermission `gorm:"foreignKey:RoleID;constraint:OnDelete:CASCADE;" json:"permissions,omitempty"`

	Timestamp
}

func (IamRole) TableName() string {
	return "iam.roles"
}

func (r *IamRole) BeforeCreate(_ *gorm.DB) (err error) {
	if r.ID == uuid.Nil {
		r.ID = uuid.New()
	}
	return
}
