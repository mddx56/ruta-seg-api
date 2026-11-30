package service

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrEmptyQuery      = errors.New("escribe una dirección o un lugar")
	ErrInvalidLocation = errors.New("las coordenadas no son válidas")
	ErrGeocoderFailed  = errors.New("el servicio de direcciones no respondió")
)

const (
	maxQueryLength = 200
	searchLimit    = 5
)

// Place es un lugar encontrado: su descripción legible y dónde queda.
type Place struct {
	Label     string  `json:"label"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Coordinate sirve para sesgar la búsqueda hacia donde está mirando el usuario.
type Coordinate struct {
	Latitude  float64
	Longitude float64
}

// Geocoder convierte texto en lugares y coordenadas en la dirección más cercana.
type Geocoder interface {
	Search(ctx context.Context, query string, near *Coordinate) ([]Place, error)
	// Reverse devuelve nil, nil cuando no hay una dirección para ese punto.
	Reverse(ctx context.Context, coordinate Coordinate) (*Place, error)
}

func validCoordinate(c Coordinate) bool {
	return c.Latitude >= -90 && c.Latitude <= 90 && c.Longitude >= -180 && c.Longitude <= 180
}

func cleanQuery(query string) (string, error) {
	query = strings.Join(strings.Fields(query), " ")
	if query == "" {
		return "", ErrEmptyQuery
	}
	if len([]rune(query)) > maxQueryLength {
		query = string([]rune(query)[:maxQueryLength])
	}
	return query, nil
}

// joinLabel arma "calle 12, barrio, ciudad" sin repetir partes ni dejar vacías.
func joinLabel(parts ...string) string {
	seen := make(map[string]bool, len(parts))
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		key := strings.ToLower(part)
		if part == "" || seen[key] {
			continue
		}
		seen[key] = true
		kept = append(kept, part)
	}
	return strings.Join(kept, ", ")
}
