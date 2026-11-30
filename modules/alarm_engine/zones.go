package alarmengine

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PostGISZones responde si un punto está dentro de cada geocerca con una sola consulta indexada:
// ST_DWithin para círculos (centro y radio en metros) y ST_Covers para polígonos, ambos sobre geography.
type PostGISZones struct {
	db *gorm.DB
}

func NewPostGISZones(db *gorm.DB) *PostGISZones {
	return &PostGISZones{db: db}
}

func (z *PostGISZones) Contains(ctx context.Context, geofenceIDs []uuid.UUID, latitude, longitude float64) (map[uuid.UUID]bool, error) {
	filter, filterArgs, err := tenant.SQLFilter(ctx, "g.tenant_id")
	if err != nil {
		return nil, err
	}

	statement := `SELECT g.id AS id,
			CASE WHEN g.type = 'CIRCLE' THEN ST_DWithin(g.center, p.point, g.radius)
			     ELSE ST_Covers(g.boundary, p.point) END AS inside
		FROM geofences g
		CROSS JOIN (SELECT ST_SetSRID(ST_MakePoint(?, ?), 4326)::geography AS point) p
		WHERE g.id IN ? AND g.status = true AND g.deleted_at IS NULL` + filter

	args := append([]any{longitude, latitude, geofenceIDs}, filterArgs...)
	var rows []struct {
		ID     uuid.UUID
		Inside bool
	}
	if err := z.db.WithContext(ctx).Raw(statement, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}

	result := make(map[uuid.UUID]bool, len(rows))
	for _, row := range rows {
		result[row.ID] = row.Inside
	}
	return result, nil
}
