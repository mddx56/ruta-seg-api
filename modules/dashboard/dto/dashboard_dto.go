package dto

const (
	MESSAGE_SUCCESS_GET_STATS = "Estadísticas obtenidas correctamente"
	MESSAGE_FAILED_GET_STATS  = "Fallo al obtener estadísticas"

	MESSAGE_SUCCESS_GET_ACTIVITY = "Actividad obtenida correctamente"
	MESSAGE_FAILED_GET_ACTIVITY  = "Fallo al obtener la actividad"
)

type DashboardStatsResponse struct {
	TotalUsers                 int64 `json:"total_users"`
	UsersWithInstallations     int64 `json:"users_with_installations"`
	SuspendedUsers             int64 `json:"suspended_users"`
	TotalDevices               int64 `json:"total_devices"`
	DevicesWithInstallation    int64 `json:"devices_with_installation"`
	DevicesWithoutInstallation int64 `json:"devices_without_installation"`
	TotalVehicles              int64 `json:"total_vehicles"`
	TotalGroups                int64 `json:"total_groups"`
}

type ActivityDay struct {
	Date           string  `json:"date"`
	ActiveVehicles int64   `json:"active_vehicles"`
	DistanceKm     float64 `json:"distance_km"`
}

type TopVehicle struct {
	Imei       string  `json:"imei"`
	Placa      string  `json:"placa"`
	DistanceKm float64 `json:"distance_km"`
	MaxSpeed   int     `json:"max_speed"`
}

type DashboardActivityResponse struct {
	Days        int           `json:"days"`
	Daily       []ActivityDay `json:"daily"`
	TopVehicles []TopVehicle  `json:"top_vehicles"`
}
