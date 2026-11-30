package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

const (
	nominatimBaseURL = "https://nominatim.openstreetmap.org"
	// La política de uso de Nominatim permite como máximo una consulta por segundo.
	nominatimMinInterval = time.Second
)

// NominatimGeocoder es el respaldo cuando Photon falla; respeta el máximo de una consulta por segundo.
type NominatimGeocoder struct {
	client  *http.Client
	baseURL string

	mutex sync.Mutex
	last  time.Time
	now   func() time.Time
	sleep func(time.Duration)
}

func NewNominatimGeocoder(client *http.Client, baseURL string) *NominatimGeocoder {
	if baseURL == "" {
		baseURL = nominatimBaseURL
	}
	return &NominatimGeocoder{client: client, baseURL: baseURL, now: time.Now, sleep: time.Sleep}
}

type nominatimPlace struct {
	DisplayName string `json:"display_name"`
	Latitude    string `json:"lat"`
	Longitude   string `json:"lon"`
}

func (g *NominatimGeocoder) Search(ctx context.Context, query string, near *Coordinate) ([]Place, error) {
	query, err := cleanQuery(query)
	if err != nil {
		return nil, err
	}
	params := url.Values{"format": {"jsonv2"}, "q": {query}, "limit": {strconv.Itoa(searchLimit)}}
	var found []nominatimPlace
	if err := g.fetch(ctx, "/search", params, &found); err != nil {
		return nil, err
	}
	places := make([]Place, 0, len(found))
	for _, item := range found {
		if place, ok := item.toPlace(); ok {
			places = append(places, place)
		}
	}
	return places, nil
}

func (g *NominatimGeocoder) Reverse(ctx context.Context, coordinate Coordinate) (*Place, error) {
	if !validCoordinate(coordinate) {
		return nil, ErrInvalidLocation
	}
	params := url.Values{"format": {"jsonv2"}, "lat": {formatFloat(coordinate.Latitude)}, "lon": {formatFloat(coordinate.Longitude)}}
	var found nominatimPlace
	if err := g.fetch(ctx, "/reverse", params, &found); err != nil {
		return nil, err
	}
	if place, ok := found.toPlace(); ok {
		return &place, nil
	}
	return nil, nil
}

func (p nominatimPlace) toPlace() (Place, bool) {
	latitude, latErr := strconv.ParseFloat(p.Latitude, 64)
	longitude, lonErr := strconv.ParseFloat(p.Longitude, 64)
	if p.DisplayName == "" || latErr != nil || lonErr != nil {
		return Place{}, false
	}
	return Place{Label: p.DisplayName, Latitude: latitude, Longitude: longitude}, true
}

func (g *NominatimGeocoder) throttle() {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	if wait := nominatimMinInterval - g.now().Sub(g.last); wait > 0 {
		g.sleep(wait)
	}
	g.last = g.now()
}

func (g *NominatimGeocoder) fetch(ctx context.Context, path string, params url.Values, target any) error {
	g.throttle()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, g.baseURL+path+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", geocoderAgent)

	response, err := g.client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrGeocoderFailed, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: nominatim respondió %d", ErrGeocoderFailed, response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxGeocodeBody)).Decode(target); err != nil {
		return fmt.Errorf("%w: %v", ErrGeocoderFailed, err)
	}
	return nil
}
