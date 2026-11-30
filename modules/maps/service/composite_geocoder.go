package service

import (
	"context"
	"errors"
	"log"
)

// FallbackGeocoder prueba el principal y, si falla o no encuentra nada, el de respaldo.
type FallbackGeocoder struct {
	primary  Geocoder
	fallback Geocoder
}

func NewFallbackGeocoder(primary, fallback Geocoder) *FallbackGeocoder {
	return &FallbackGeocoder{primary: primary, fallback: fallback}
}

func isUserError(err error) bool {
	return errors.Is(err, ErrEmptyQuery) || errors.Is(err, ErrInvalidLocation)
}

func (g *FallbackGeocoder) Search(ctx context.Context, query string, near *Coordinate) ([]Place, error) {
	places, err := g.primary.Search(ctx, query, near)
	if err == nil && len(places) > 0 || isUserError(err) {
		return places, err
	}
	if err != nil {
		log.Printf("[maps] el buscador principal falló, se usa el de respaldo: %v", err)
	}
	return g.fallback.Search(ctx, query, near)
}

func (g *FallbackGeocoder) Reverse(ctx context.Context, coordinate Coordinate) (*Place, error) {
	place, err := g.primary.Reverse(ctx, coordinate)
	if err == nil && place != nil || isUserError(err) {
		return place, err
	}
	if err != nil {
		log.Printf("[maps] la dirección inversa principal falló, se usa el respaldo: %v", err)
	}
	return g.fallback.Reverse(ctx, coordinate)
}
