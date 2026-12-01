package service

import (
	"regexp"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_type/dto"
)

var (
	iconPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// DefaultColor es el color de un tipo al que no se le asignó uno.
const DefaultColor = "#6B7280"

// normalizeIcon valida un nombre de icono. Vacío significa "sin icono" y devuelve nil.
func normalizeIcon(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	name := strings.TrimSpace(*raw)
	if name == "" {
		return nil, nil
	}
	if !iconPattern.MatchString(name) {
		return nil, dto.ErrInvalidIcon
	}
	return &name, nil
}

func normalizeColor(raw string) (string, error) {
	color := strings.TrimSpace(raw)
	if !colorPattern.MatchString(color) {
		return "", dto.ErrInvalidColor
	}
	return strings.ToUpper(color), nil
}

// fieldChanges son los campos de presentación ya validados que se aplican a un tipo.
type fieldChanges struct {
	iconWeb       *string
	setIconWeb    bool
	iconMobile    *string
	setIconMobile bool
	color         string
	setColor      bool
}

func parseFieldChanges(iconWeb, iconMobile, color *string) (fieldChanges, error) {
	var changes fieldChanges
	var err error

	if iconWeb != nil {
		if changes.iconWeb, err = normalizeIcon(iconWeb); err != nil {
			return changes, err
		}
		changes.setIconWeb = true
	}
	if iconMobile != nil {
		if changes.iconMobile, err = normalizeIcon(iconMobile); err != nil {
			return changes, err
		}
		changes.setIconMobile = true
	}
	if color != nil {
		if changes.color, err = normalizeColor(*color); err != nil {
			return changes, err
		}
		changes.setColor = true
	}
	return changes, nil
}

func (c fieldChanges) apply(vehicleType *entities.VehicleType) {
	if c.setIconWeb {
		vehicleType.IconWeb = c.iconWeb
	}
	if c.setIconMobile {
		vehicleType.IconMobile = c.iconMobile
	}
	if c.setColor {
		vehicleType.Color = c.color
	}
}

func toResponse(vehicleType entities.VehicleType) dto.VehicleTypeResponse {
	color := vehicleType.Color
	if color == "" {
		color = DefaultColor
	}
	return dto.VehicleTypeResponse{
		ID:         vehicleType.ID,
		TypeName:   vehicleType.TypeName,
		Code:       vehicleType.Code,
		IconWeb:    vehicleType.IconWeb,
		IconMobile: vehicleType.IconMobile,
		Color:      color,
	}
}
