package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	searchCacheTTL  = 24 * time.Hour
	reverseCacheTTL = 30 * 24 * time.Hour
	// Cuatro decimales son unos 11 metros: vehículos parados en el mismo lugar comparten dirección.
	reverseKeyDecimals = 4
	searchBiasDecimals = 2
	cacheKeyPrefix     = "maps:geo:"
	notFoundMarker     = "null"
)

// Cache guarda texto con vencimiento; si falla, el geocodificador consulta igual al proveedor.
type Cache interface {
	Get(ctx context.Context, key string) (string, bool)
	Set(ctx context.Context, key, value string, ttl time.Duration)
}

// CachedGeocoder evita repetir consultas: las direcciones casi no cambian y los proveedores piden uso moderado.
type CachedGeocoder struct {
	inner Geocoder
	cache Cache
}

func NewCachedGeocoder(inner Geocoder, cache Cache) *CachedGeocoder {
	return &CachedGeocoder{inner: inner, cache: cache}
}

func round(value float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(value*factor) / factor
}

func searchKey(query string, near *Coordinate) string {
	key := cacheKeyPrefix + "s:" + strings.ToLower(query)
	if near != nil && validCoordinate(*near) {
		key += fmt.Sprintf("@%.*f,%.*f", searchBiasDecimals, round(near.Latitude, searchBiasDecimals), searchBiasDecimals, round(near.Longitude, searchBiasDecimals))
	}
	return key
}

func reverseKey(c Coordinate) string {
	return fmt.Sprintf("%sr:%.*f,%.*f", cacheKeyPrefix, reverseKeyDecimals, round(c.Latitude, reverseKeyDecimals), reverseKeyDecimals, round(c.Longitude, reverseKeyDecimals))
}

func (g *CachedGeocoder) Search(ctx context.Context, query string, near *Coordinate) ([]Place, error) {
	cleaned, err := cleanQuery(query)
	if err != nil {
		return nil, err
	}
	key := searchKey(cleaned, near)
	if raw, ok := g.cache.Get(ctx, key); ok {
		var places []Place
		if json.Unmarshal([]byte(raw), &places) == nil {
			return places, nil
		}
	}

	places, err := g.inner.Search(ctx, cleaned, near)
	if err != nil {
		return nil, err
	}
	if len(places) > 0 {
		if encoded, marshalErr := json.Marshal(places); marshalErr == nil {
			g.cache.Set(ctx, key, string(encoded), searchCacheTTL)
		}
	}
	return places, nil
}

func (g *CachedGeocoder) Reverse(ctx context.Context, coordinate Coordinate) (*Place, error) {
	if !validCoordinate(coordinate) {
		return nil, ErrInvalidLocation
	}
	key := reverseKey(coordinate)
	if raw, ok := g.cache.Get(ctx, key); ok {
		if raw == notFoundMarker {
			return nil, nil
		}
		var place Place
		if json.Unmarshal([]byte(raw), &place) == nil {
			return &place, nil
		}
	}

	place, err := g.inner.Reverse(ctx, coordinate)
	if err != nil {
		return nil, err
	}
	if place == nil {
		g.cache.Set(ctx, key, notFoundMarker, searchCacheTTL)
		return nil, nil
	}
	if encoded, marshalErr := json.Marshal(place); marshalErr == nil {
		g.cache.Set(ctx, key, string(encoded), reverseCacheTTL)
	}
	return place, nil
}
