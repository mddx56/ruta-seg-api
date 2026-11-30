package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	photonBaseURL  = "https://photon.komoot.io"
	geocoderAgent  = "RutaSegura/1.0"
	maxGeocodeBody = 1 << 20
)

// PhotonGeocoder usa Photon (datos de OpenStreetMap), pensado para buscar mientras se escribe.
type PhotonGeocoder struct {
	client  *http.Client
	baseURL string
}

func NewPhotonGeocoder(client *http.Client, baseURL string) *PhotonGeocoder {
	if baseURL == "" {
		baseURL = photonBaseURL
	}
	return &PhotonGeocoder{client: client, baseURL: baseURL}
}

type photonResponse struct {
	Features []struct {
		Geometry struct {
			Coordinates []float64 `json:"coordinates"`
		} `json:"geometry"`
		Properties struct {
			Name        string `json:"name"`
			Street      string `json:"street"`
			HouseNumber string `json:"housenumber"`
			District    string `json:"district"`
			City        string `json:"city"`
			State       string `json:"state"`
			Country     string `json:"country"`
		} `json:"properties"`
	} `json:"features"`
}

func (g *PhotonGeocoder) Search(ctx context.Context, query string, near *Coordinate) ([]Place, error) {
	query, err := cleanQuery(query)
	if err != nil {
		return nil, err
	}
	params := url.Values{"q": {query}, "limit": {strconv.Itoa(searchLimit)}}
	if near != nil && validCoordinate(*near) {
		params.Set("lat", formatFloat(near.Latitude))
		params.Set("lon", formatFloat(near.Longitude))
	}
	return g.fetch(ctx, "/api/", params)
}

func (g *PhotonGeocoder) Reverse(ctx context.Context, coordinate Coordinate) (*Place, error) {
	if !validCoordinate(coordinate) {
		return nil, ErrInvalidLocation
	}
	params := url.Values{"lat": {formatFloat(coordinate.Latitude)}, "lon": {formatFloat(coordinate.Longitude)}, "limit": {"1"}}
	places, err := g.fetch(ctx, "/reverse", params)
	if err != nil || len(places) == 0 {
		return nil, err
	}
	return &places[0], nil
}

func (g *PhotonGeocoder) fetch(ctx context.Context, path string, params url.Values) ([]Place, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, g.baseURL+path+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", geocoderAgent)

	response, err := g.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGeocoderFailed, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: photon respondió %d", ErrGeocoderFailed, response.StatusCode)
	}

	var body photonResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, maxGeocodeBody)).Decode(&body); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGeocoderFailed, err)
	}

	places := make([]Place, 0, len(body.Features))
	for _, feature := range body.Features {
		if len(feature.Geometry.Coordinates) < 2 {
			continue
		}
		p := feature.Properties
		street := strings.TrimSpace(p.Street + " " + p.HouseNumber)
		label := joinLabel(p.Name, street, p.District, p.City, p.State, p.Country)
		if label == "" {
			continue
		}
		places = append(places, Place{Label: label, Latitude: feature.Geometry.Coordinates[1], Longitude: feature.Geometry.Coordinates[0]})
	}
	return places, nil
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', 6, 64)
}
