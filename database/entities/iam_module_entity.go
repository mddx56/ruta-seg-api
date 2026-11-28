package entities

type IamModuleKind string

const (
	IamModuleKindTenant   IamModuleKind = "tenant"
	IamModuleKindPlatform IamModuleKind = "platform"
)

// IamModule agrupa interfaces en un área funcional (fleet, monitoring, platform).
// Es compartido entre clientes: la pantalla concreta es cada IamInterface.
type IamModule struct {
	Code  string `gorm:"primaryKey;type:varchar(50)" json:"code"`
	Label string `gorm:"type:varchar(100);not null" json:"label"`

	// Link es la ruta propia del módulo, solo si tiene página; nil si solo agrupa interfaces en el menú.
	Link *string `gorm:"type:varchar(200)" json:"link,omitempty"`
	Icon *string `gorm:"type:varchar(50)" json:"icon,omitempty"`

	Kind IamModuleKind `gorm:"type:varchar(20);not null;default:'tenant'" json:"kind"`
	Sort int           `gorm:"not null;default:0" json:"sort"`

	Timestamp
}

func (IamModule) TableName() string {
	return "iam.modules"
}
