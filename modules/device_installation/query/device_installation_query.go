package query

import (
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/Caknoooo/go-pagination"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type CreatedBy struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"nombre"`
}

type Owner struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Email    string    `json:"email"`
	ImageURL string    `json:"image_url,omitempty"`
}

type DeviceInstallation struct {
	InstallationID uuid.UUID  `json:"installation_id"`
	Imei           string     `json:"imei"`
	VehicleID      uuid.UUID  `json:"-"`
	Chassis        *string    `json:"chasis" gorm:"-"`
	InstalledAt    time.Time  `json:"installed_at"`
	RemovedAt      *time.Time `json:"removed_at,omitempty"`
	InstallReason  *string    `json:"install_reason,omitempty"`
	RemovalReason  *string    `json:"removal_reason,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	Status         bool       `json:"status"`

	CreatedBy      *CreatedBy `json:"created_by" gorm:"-"`
	Owner          *Owner     `json:"owner,omitempty" gorm:"-"`
	VehicleMake    string     `json:"vehicle_make,omitempty" gorm:"-"`
	VehicleModel   string     `json:"vehicle_model,omitempty" gorm:"-"`
	UserCreationID *uuid.UUID `json:"-"`

	Device       *entities.Device  `json:"device,omitempty" gorm:"foreignKey:Imei;references:IMEI"`
	Vehicle      *entities.Vehicle `json:"vehicle,omitempty" gorm:"foreignKey:VehicleID"`
	UserCreation *entities.User    `json:"-" gorm:"foreignKey:UserCreationID"`
}

const (
	StatusActive  = "active"
	StatusRemoved = "removed"
)

type DeviceInstallationFilter struct {
	pagination.BaseFilter
	Status string `form:"status"`
}

func (f *DeviceInstallationFilter) ApplyFilters(query *gorm.DB) *gorm.DB {
	switch f.Status {
	case StatusActive:
		query = query.Where("removed_at IS NULL")
	case StatusRemoved:
		query = query.Where("removed_at IS NOT NULL")
	}

	if term := strings.TrimSpace(f.Pagination.Search); term != "" {
		like := utils.LikePattern(term)
		query = query.Where(`(imei ILIKE ? OR work_order_id ILIKE ?
			OR vehicle_id IN (SELECT id FROM vehicles WHERE placa ILIKE ? OR chassis ILIKE ?
				OR user_id IN (SELECT id FROM users WHERE name ILIKE ? OR email ILIKE ?)))`,
			like, like, like, like, like, like)
	}
	return query
}

// Enrich completa los datos derivados que la tabla necesita (quien instalo, dueño, marca y modelo).
func Enrich(installations []DeviceInstallation) {
	for i := range installations {
		installation := &installations[i]

		if installation.UserCreation != nil {
			installation.CreatedBy = &CreatedBy{ID: installation.UserCreation.ID, Name: installation.UserCreation.Name}
		}
		vehicle := installation.Vehicle
		if vehicle == nil {
			continue
		}
		installation.Chassis = vehicle.Chassis
		if vehicle.User != nil {
			installation.Owner = &Owner{ID: vehicle.User.ID, Name: vehicle.User.Name, Email: vehicle.User.Email, ImageURL: vehicle.User.ImageUrl}
		}
		if vehicle.Model != nil {
			installation.VehicleModel = vehicle.Model.ModelName
			if vehicle.Model.Make != nil {
				installation.VehicleMake = vehicle.Model.Make.MakeName
			}
		}
	}
}

// RequiredIncludes son las relaciones que la lista siempre carga.
var RequiredIncludes = []string{"Device", "Vehicle", "Vehicle.User", "Vehicle.Model", "Vehicle.Model.Make", "UserCreation"}

func (f *DeviceInstallationFilter) GetTableName() string {
	return "device_installations"
}

// GetSearchFields queda vacio a proposito: la busqueda se arma completa en ApplyFilters para que el total coincida.
func (f *DeviceInstallationFilter) GetSearchFields() []string {
	return nil
}

func (f *DeviceInstallationFilter) GetDefaultSort() string {
	return "installed_at desc"
}

func (f *DeviceInstallationFilter) GetIncludes() []string {
	return f.Includes
}

func (f *DeviceInstallationFilter) GetPagination() pagination.PaginationRequest {
	return f.Pagination
}

func (f *DeviceInstallationFilter) Validate() {
	var validIncludes []string
	allowedIncludes := f.GetAllowedIncludes()
	for _, include := range f.Includes {
		if allowedIncludes[include] {
			validIncludes = append(validIncludes, include)
		}
	}
	f.Includes = validIncludes
}

func (f *DeviceInstallationFilter) GetAllowedIncludes() map[string]bool {
	allowed := make(map[string]bool, len(RequiredIncludes))
	for _, include := range RequiredIncludes {
		allowed[include] = true
	}
	return allowed
}
