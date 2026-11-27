package entities

import (
	"database/sql/driver"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Tenant es cada empresa cliente de la plataforma (Ruta Segura, Vian, ...).
type Tenant struct {
	ID                  uuid.UUID      `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	Slug                string         `gorm:"type:varchar(50);uniqueIndex;not null" json:"slug"`
	Name                string         `gorm:"type:varchar(100);not null" json:"name"`
	Domains             StringList     `gorm:"type:jsonb;not null;default:'[]'" json:"domains"`
	NotificationsAPIKey *string        `gorm:"type:text" json:"-"`
	Settings            TenantSettings `gorm:"type:jsonb;not null;default:'{}'" json:"settings"`

	Timestamp
}

func (Tenant) TableName() string {
	return "tenants"
}

func (t *Tenant) BeforeCreate(tx *gorm.DB) (err error) {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	return
}

// TenantSettings son las reglas de negocio y el branding propios de cada tenant.
// Una clave ausente vale el comportamiento original de Ruta Segura, así que
// agregar una regla nueva no obliga a actualizar las filas existentes.
type TenantSettings struct {
	Vehicle  VehicleRules   `json:"vehicle"`
	Auth     AuthRules      `json:"auth"`
	Branding TenantBranding `json:"branding"`
}

// AuthRules: a diferencia del resto, una clave ausente deshabilita la opción;
// el login con Google solo está configurado para Ruta Segura.
type AuthRules struct {
	GoogleLogin *bool `json:"google_login,omitempty"`
}

func (r AuthRules) IsGoogleLoginEnabled() bool {
	return r.GoogleLogin != nil && *r.GoogleLogin
}

type VehicleRules struct {
	PlateRequired   *bool `json:"plate_required,omitempty"`
	ChassisRequired *bool `json:"chassis_required,omitempty"`
}

func (r VehicleRules) IsPlateRequired() bool {
	return r.PlateRequired == nil || *r.PlateRequired
}

func (r VehicleRules) IsChassisRequired() bool {
	return r.ChassisRequired != nil && *r.ChassisRequired
}

type TenantBranding struct {
	AppName        string `json:"app_name,omitempty"`
	LogoURL        string `json:"logo_url,omitempty"`
	PrimaryColor   string `json:"primary_color,omitempty"`
	SecondaryColor string `json:"secondary_color,omitempty"`
}

// Value devuelve string y no []byte: con PreferSimpleProtocol el driver manda []byte como bytea y Postgres lo rechaza como json.
func (s TenantSettings) Value() (driver.Value, error) {
	encoded, err := json.Marshal(s)
	return string(encoded), err
}

func (s *TenantSettings) Scan(value any) error {
	return scanJSON(value, s)
}

// StringList se guarda como arreglo JSON (jsonb).
type StringList []string

func (l StringList) Value() (driver.Value, error) {
	if l == nil {
		return "[]", nil
	}
	encoded, err := json.Marshal(l)
	return string(encoded), err
}

func (l *StringList) Scan(value any) error {
	return scanJSON(value, l)
}

func scanJSON(value any, target any) error {
	switch v := value.(type) {
	case nil:
		return nil
	case []byte:
		if len(v) == 0 {
			return nil
		}
		return json.Unmarshal(v, target)
	case string:
		if v == "" {
			return nil
		}
		return json.Unmarshal([]byte(v), target)
	default:
		return errors.New("tipo no soportado para columna jsonb")
	}
}
