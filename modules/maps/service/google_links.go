package service

import "fmt"

// PlaceURL es el enlace de Google Maps que abre un punto; sirve para las notificaciones.
func PlaceURL(latitude, longitude float64) string {
	return fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%.6f,%.6f", latitude, longitude)
}
