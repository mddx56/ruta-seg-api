package entities

// IamClient es cada aplicación desde la que se usa el sistema (web, mobile).
type IamClient struct {
	Code  string `gorm:"primaryKey;type:varchar(20)" json:"code"`
	Label string `gorm:"type:varchar(50);not null" json:"label"`

	// SessionTTLMinutes es la duración de sesión propia del cliente; nil usa la general.
	SessionTTLMinutes *int `gorm:"type:integer" json:"session_ttl_minutes,omitempty"`

	Timestamp
}

func (IamClient) TableName() string {
	return "iam.clients"
}
