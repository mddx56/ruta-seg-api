package entities

// IamInterface es una pantalla de un cliente dentro de un módulo (por ejemplo web.fleet.vehicles).
type IamInterface struct {
	Code string `gorm:"primaryKey;type:varchar(120)" json:"code"`

	ClientCode string     `gorm:"type:varchar(20);not null;index;uniqueIndex:ux_iam_interfaces_client_link" json:"client_code"`
	Client     *IamClient `gorm:"foreignKey:ClientCode;references:Code" json:"client,omitempty"`

	ModuleCode string     `gorm:"type:varchar(50);not null;index" json:"module_code"`
	Module     *IamModule `gorm:"foreignKey:ModuleCode;references:Code" json:"module,omitempty"`

	Label string `gorm:"type:varchar(100);not null" json:"label"`

	// Link es la ruta de la pantalla en su cliente (ruta del SPA, o ruta interna o deep link de la app); único por cliente.
	Link string  `gorm:"type:varchar(200);not null;uniqueIndex:ux_iam_interfaces_client_link" json:"link"`
	Icon *string `gorm:"type:varchar(50)" json:"icon,omitempty"`
	Sort int     `gorm:"not null;default:0" json:"sort"`

	Timestamp
}

func (IamInterface) TableName() string {
	return "iam.interfaces"
}
