package service

import (
	"context"
	"sort"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/modules/dashboard/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"gorm.io/gorm"
)

const (
	activityTimeZone     = "America/La_Paz"
	activeVehicleMinKm   = 0.1
	topVehiclesLimit     = 5
	maxSegmentMeters     = 5000
	maxSegmentGapMinutes = 10
	minMovingSpeedKmh    = 3
)

type dailyVehicleActivity struct {
	Day      string
	Imei     string
	Meters   float64
	MaxSpeed int
}

type vehiclePlate struct {
	Imei  string
	Placa string
}

type DashboardService interface {
	GetStats(ctx context.Context) (dto.DashboardStatsResponse, error)
	GetActivity(ctx context.Context, days int) (dto.DashboardActivityResponse, error)
}

type dashboardService struct {
	db *gorm.DB
}

func NewDashboardService(db *gorm.DB) DashboardService {
	return &dashboardService{
		db: db,
	}
}

func (s *dashboardService) GetStats(ctx context.Context) (dto.DashboardStatsResponse, error) {
	var stats dto.DashboardStatsResponse

	// Total de usuarios
	if err := s.db.WithContext(ctx).Table("users").Count(&stats.TotalUsers).Error; err != nil {
		return stats, err
	}

	// Usuarios suspendidos (bloqueados)
	if err := s.db.WithContext(ctx).Table("users").Where("is_blocked = ?", true).Count(&stats.SuspendedUsers).Error; err != nil {
		return stats, err
	}

	// Usuarios con instalaciones activas (usando DISTINCT)
	if err := s.db.WithContext(ctx).
		Table("device_installations").
		Select("COUNT(DISTINCT user_creation_id)").
		Where("removed_at IS NULL AND user_creation_id IS NOT NULL").
		Scan(&stats.UsersWithInstallations).Error; err != nil {
		return stats, err
	}

	// Total de dispositivos
	if err := s.db.WithContext(ctx).Table("devices").Count(&stats.TotalDevices).Error; err != nil {
		return stats, err
	}

	// Dispositivos con instalación activa
	if err := s.db.WithContext(ctx).
		Table("devices").
		Joins("INNER JOIN device_installations ON devices.imei = device_installations.imei").
		Where("device_installations.removed_at IS NULL").
		Count(&stats.DevicesWithInstallation).Error; err != nil {
		return stats, err
	}

	// Dispositivos sin instalación
	stats.DevicesWithoutInstallation = stats.TotalDevices - stats.DevicesWithInstallation

	// Total de vehículos
	if err := s.db.WithContext(ctx).Table("vehicles").Count(&stats.TotalVehicles).Error; err != nil {
		return stats, err
	}

	// Total de grupos
	if err := s.db.WithContext(ctx).Table("groups").Count(&stats.TotalGroups).Error; err != nil {
		return stats, err
	}

	return stats, nil
}

func (s *dashboardService) GetActivity(ctx context.Context, days int) (dto.DashboardActivityResponse, error) {
	response := dto.DashboardActivityResponse{Days: days, Daily: []dto.ActivityDay{}, TopVehicles: []dto.TopVehicle{}}

	location, err := time.LoadLocation(activityTimeZone)
	if err != nil {
		location = time.FixedZone(activityTimeZone, -4*60*60)
	}
	today := time.Now().In(location)
	firstDay := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, location).AddDate(0, 0, -(days - 1))

	tenantFilter, tenantArgs, err := tenant.SQLFilter(ctx, "d.tenant_id")
	if err != nil {
		return response, err
	}

	query := `
		WITH p AS (
			SELECT pos.device_id, pos.device_time, pos.speed, pos.geom,
				LAG(pos.geom) OVER w AS prev_geom,
				LAG(pos.device_time) OVER w AS prev_time
			FROM positions pos
			JOIN devices d ON d.imei = pos.device_id
			WHERE pos.device_time >= ? AND pos.geom IS NOT NULL` + tenantFilter + `
			WINDOW w AS (PARTITION BY pos.device_id ORDER BY pos.device_time)
		)
		SELECT to_char(device_time AT TIME ZONE '` + activityTimeZone + `', 'YYYY-MM-DD') AS day,
			device_id AS imei,
			COALESCE(SUM(
				CASE WHEN prev_geom IS NOT NULL
					AND speed >= ?
					AND device_time - prev_time <= make_interval(mins => ?)
					AND ST_DistanceSphere(geom, prev_geom) <= ?
				THEN ST_DistanceSphere(geom, prev_geom) ELSE 0 END
			), 0) AS meters,
			COALESCE(MAX(speed), 0) AS max_speed
		FROM p
		GROUP BY 1, 2`

	args := append([]any{firstDay}, tenantArgs...)
	args = append(args, minMovingSpeedKmh, maxSegmentGapMinutes, maxSegmentMeters)

	var rows []dailyVehicleActivity
	if err := s.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return response, err
	}

	activeByDay := map[string]int64{}
	metersByDay := map[string]float64{}
	metersByVehicle := map[string]float64{}
	maxSpeedByVehicle := map[string]int{}
	for _, row := range rows {
		metersByDay[row.Day] += row.Meters
		if row.Meters/1000 >= activeVehicleMinKm {
			activeByDay[row.Day]++
		}
		metersByVehicle[row.Imei] += row.Meters
		if row.MaxSpeed > maxSpeedByVehicle[row.Imei] {
			maxSpeedByVehicle[row.Imei] = row.MaxSpeed
		}
	}

	for offset := 0; offset < days; offset++ {
		day := firstDay.AddDate(0, 0, offset).Format("2006-01-02")
		response.Daily = append(response.Daily, dto.ActivityDay{
			Date:           day,
			ActiveVehicles: activeByDay[day],
			DistanceKm:     roundTo(metersByDay[day]/1000, 1),
		})
	}

	imeis := make([]string, 0, len(metersByVehicle))
	for imei, meters := range metersByVehicle {
		if meters > 0 {
			imeis = append(imeis, imei)
		}
	}
	sort.Slice(imeis, func(i, j int) bool { return metersByVehicle[imeis[i]] > metersByVehicle[imeis[j]] })
	if len(imeis) > topVehiclesLimit {
		imeis = imeis[:topVehiclesLimit]
	}
	if len(imeis) == 0 {
		return response, nil
	}

	plates, err := s.findPlates(ctx, imeis)
	if err != nil {
		return response, err
	}
	for _, imei := range imeis {
		response.TopVehicles = append(response.TopVehicles, dto.TopVehicle{
			Imei:       imei,
			Placa:      plates[imei],
			DistanceKm: roundTo(metersByVehicle[imei]/1000, 1),
			MaxSpeed:   maxSpeedByVehicle[imei],
		})
	}
	return response, nil
}

func (s *dashboardService) findPlates(ctx context.Context, imeis []string) (map[string]string, error) {
	filter, args, err := tenant.SQLFilter(ctx, "di.tenant_id")
	if err != nil {
		return nil, err
	}

	var rows []vehiclePlate
	err = s.db.WithContext(ctx).Raw(`
		SELECT di.imei AS imei, COALESCE(v.placa, '') AS placa
		FROM device_installations di
		JOIN vehicles v ON v.id = di.vehicle_id
		WHERE di.removed_at IS NULL AND di.imei IN ?`+filter, append([]any{imeis}, args...)...).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	plates := make(map[string]string, len(rows))
	for _, row := range rows {
		plates[row.Imei] = row.Placa
	}
	return plates, nil
}

func roundTo(value float64, decimals int) float64 {
	factor := 1.0
	for i := 0; i < decimals; i++ {
		factor *= 10
	}
	return float64(int64(value*factor+0.5)) / factor
}
