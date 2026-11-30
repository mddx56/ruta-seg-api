package service

import (
	"net/http"
	"time"
)

const geocoderTimeout = 4 * time.Second

// NewDefaultGeocoder arma Photon con Nominatim de respaldo; con caché si se entrega una.
func NewDefaultGeocoder(cache Cache) Geocoder {
	client := &http.Client{Timeout: geocoderTimeout}
	var geocoder Geocoder = NewFallbackGeocoder(NewPhotonGeocoder(client, ""), NewNominatimGeocoder(client, ""))
	if cache != nil {
		geocoder = NewCachedGeocoder(geocoder, cache)
	}
	return geocoder
}
