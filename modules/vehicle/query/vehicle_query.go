package query

import (
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"github.com/Caknoooo/go-pagination"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Vehicle struct {
	ID            uuid.UUID                     `json:"id"`
	Placa         *string                       `json:"placa"`
	Description   *string                       `json:"description,omitempty"`
	Year          *int                          `json:"year,omitempty"`
	KmLiter       *float64                      `json:"km_liter,omitempty"`
	Chassis       *string                       `json:"chasis"`
	Color         *string                       `json:"color,omitempty"`
	PhotoURL      *string                       `json:"photo_url,omitempty"`
	Status        bool                          `json:"status"`
	ModelID       uuid.UUID                     `json:"model_id"`
	UserID        uuid.UUID                     `json:"user_id"`
	CreatedAt     time.Time                     `json:"created_at"`
	UpdatedAt     time.Time                     `json:"updated_at"`
	User          *entities.User                `json:"user,omitempty" gorm:"foreignKey:UserID"`
	Model         *entities.Model               `json:"model,omitempty" gorm:"foreignKey:ModelID"`
	Installations []entities.DeviceInstallation `json:"installations,omitempty" gorm:"foreignKey:VehicleID"`
}

func (v *Vehicle) ToResponse() dto.VehicleResponse {
	resp := dto.VehicleResponse{
		ID:          v.ID,
		Placa:       entities.Vehicle{Placa: v.Placa}.PlateText(),
		Description: v.Description,
		Year:        v.Year,
		KmLiter:     v.KmLiter,
		Chassis:     v.Chassis,
		Color:       v.Color,
		PhotoURL:    v.PhotoURL,
		CreatedAt:   v.CreatedAt,
		UpdatedAt:   v.UpdatedAt,
		Status:      v.Status,
	}

	if v.User != nil {
		resp.User = &dto.UserInfo{
			ID:       v.User.ID,
			Name:     v.User.Name,
			Email:    v.User.Email,
			ImageURL: v.User.ImageUrl,
		}
	}

	if v.Model != nil {
		modelInfo := &dto.ModelInfo{
			ID:        v.Model.ID,
			ModelName: v.Model.ModelName,
			EngineCC:  v.Model.EngineCC,
		}
		if v.Model.VehicleType != nil {
			modelInfo.VehicleType = &dto.VehicleTypeInfo{ID: v.Model.VehicleType.ID, Name: v.Model.VehicleType.TypeName, IconWeb: v.Model.VehicleType.IconWeb, IconMobile: v.Model.VehicleType.IconMobile, Color: v.Model.VehicleType.Color}
		}
		if v.Model.Subtype != nil {
			modelInfo.Subtype = &dto.SubtypeInfo{ID: v.Model.Subtype.ID, Name: v.Model.Subtype.Name}
		}
		if v.Model.Make != nil {
			modelInfo.Make = &dto.MakeInfo{
				ID:       v.Model.Make.ID,
				MakeName: v.Model.Make.MakeName,
			}
		}
		resp.Model = modelInfo
	}

	// Find active installation
	for _, inst := range v.Installations {
		if inst.RemovedAt == nil {
			resp.ActiveInstallation = &dto.VehicleInstallationInfo{
				InstallationID: inst.InstallationID,
				DeviceIMEI:     inst.Imei,
				InstalledAt:    inst.InstalledAt,
			}

			// Try to find group info if available through device relations
			// Note: This requires preloading Device and its GroupDevices
			if inst.Device != nil && len(inst.Device.GroupDevices) > 0 {
				groupDevice := inst.Device.GroupDevices[0]
				if groupDevice.Group != nil {
					resp.Group = &dto.GroupInfo{
						ID:   groupDevice.Group.ID,
						Name: groupDevice.Group.Name,
					}
				}
			}
			break
		}
	}

	return resp
}

type VehicleFilter struct {
	pagination.BaseFilter
	// OwnerID lo fija el controlador para el usuario común; nunca viene de la URL.
	OwnerID       *uuid.UUID `form:"-" json:"-"`
	VehicleTypeID string     `form:"vehicle_type_id" json:"-"`
	MakeID        string     `form:"make_id" json:"-"`
	// HasGPS: "true" = con dispositivo instalado, "false" = sin dispositivo.
	HasGPS string `form:"has_gps" json:"-"`
}

// ApplyFilters aplica todo (también la búsqueda) para que el total y los datos coincidan:
// la librería de paginación solo aplica su búsqueda propia a los datos, no al conteo.
func (f *VehicleFilter) ApplyFilters(query *gorm.DB) *gorm.DB {
	query = query.Where("status = ?", true)

	if f.OwnerID != nil {
		query = query.Where("user_id = ?", *f.OwnerID)
	}
	if id, err := uuid.Parse(f.VehicleTypeID); err == nil {
		query = query.Where("model_id IN (SELECT id FROM models WHERE vehicle_type_id = ?)", id)
	}
	if id, err := uuid.Parse(f.MakeID); err == nil {
		query = query.Where("model_id IN (SELECT id FROM models WHERE make_id = ?)", id)
	}
	switch f.HasGPS {
	case "true":
		query = query.Where("EXISTS (SELECT 1 FROM device_installations di WHERE di.vehicle_id = vehicles.id AND di.removed_at IS NULL AND di.status = true)")
	case "false":
		query = query.Where("NOT EXISTS (SELECT 1 FROM device_installations di WHERE di.vehicle_id = vehicles.id AND di.removed_at IS NULL AND di.status = true)")
	}

	if term := strings.TrimSpace(f.Pagination.Search); term != "" {
		like := utils.LikePattern(term)
		query = query.Where(`(placa ILIKE ? OR chassis ILIKE ? OR description ILIKE ?
			OR user_id IN (SELECT id FROM users WHERE name ILIKE ? OR email ILIKE ? OR username ILIKE ?)
			OR model_id IN (SELECT m.id FROM models m JOIN makes k ON k.id = m.make_id WHERE m.model_name ILIKE ? OR k.make_name ILIKE ?))`,
			like, like, like, like, like, like, like, like)
	}
	return query
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (f *VehicleFilter) GetTableName() string {
	return "vehicles"
}

// GetSearchFields queda vacío a propósito: la búsqueda se arma completa en ApplyFilters.
func (f *VehicleFilter) GetSearchFields() []string {
	return nil
}

func (f *VehicleFilter) GetDefaultSort() string {
	return "created_at desc"
}

func (f *VehicleFilter) GetIncludes() []string {
	return f.Includes
}

func (f *VehicleFilter) GetPagination() pagination.PaginationRequest {
	return f.Pagination
}

func (f *VehicleFilter) Validate() {
	var validIncludes []string
	allowedIncludes := f.GetAllowedIncludes()
	for _, include := range f.Includes {
		if allowedIncludes[include] {
			validIncludes = append(validIncludes, include)
		}
	}
	f.Includes = validIncludes
}

func (f *VehicleFilter) GetAllowedIncludes() map[string]bool {
	// Según repos original, se incluyen:
	// Preload("User").
	// Preload("Model").
	// Preload("Model.Make").
	return map[string]bool{
		"User":                              true,
		"Model":                             true,
		"Model.Make":                        true,
		"Model.VehicleType":                 true,
		"Model.Subtype":                     true,
		"Installations":                     true,
		"Installations.Device":              true,
		"Installations.Device.GroupDevices": true,
		"Installations.Device.GroupDevices.Group": true,
	}
}
