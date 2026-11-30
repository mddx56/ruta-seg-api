package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/geofence/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

const circleSegmentsPerQuarter = 16

// Point es un vértice ya validado; el repositorio solo lo serializa para PostGIS.
type Point struct {
	Latitude  float64
	Longitude float64
}

// GeofenceWrite es la forma completa que se persiste (alta o reemplazo de una geocerca).
type GeofenceWrite struct {
	Name        string
	Description *string
	Color       *string
	Type        string
	Radius      *float64
	Points      []Point
}

type GeofenceRecord struct {
	entities.Geofence
	GeometryJSON string
}

type GeofenceRepository interface {
	Create(ctx context.Context, id, createdByID uuid.UUID, write GeofenceWrite) error
	Update(ctx context.Context, id uuid.UUID, write GeofenceWrite, geometryChanged bool) error
	ChangeStatus(ctx context.Context, id uuid.UUID) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
	FindAll(ctx context.Context, includeInactive bool, owner *uuid.UUID) ([]GeofenceRecord, error)
	FindByID(ctx context.Context, id uuid.UUID, owner *uuid.UUID) (GeofenceRecord, error)
	NameExists(ctx context.Context, name string, excludeID uuid.UUID) (bool, error)
	Usage(ctx context.Context, id uuid.UUID) (dto.GeofenceUsage, error)
}

type geofenceRepository struct {
	db *gorm.DB
}

func NewGeofenceRepository(injector *do.Injector) (GeofenceRepository, error) {
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	return &geofenceRepository{db: db}, nil
}

type geofenceRow struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Name         string
	Description  *string
	Color        *string
	Type         string
	Radius       *float64
	Version      int
	Status       bool
	CreatedByID  uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
	GeometryJSON string
}

func (row geofenceRow) toRecord() GeofenceRecord {
	return GeofenceRecord{
		Geofence: entities.Geofence{
			ID:          row.ID,
			TenantID:    row.TenantID,
			Name:        row.Name,
			Description: row.Description,
			Color:       row.Color,
			Type:        row.Type,
			Radius:      row.Radius,
			Version:     row.Version,
			CreatedByID: row.CreatedByID,
			Timestamp:   entities.Timestamp{CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Status: row.Status},
		},
		GeometryJSON: row.GeometryJSON,
	}
}

func geometryColumns(write GeofenceWrite) (centerSQL, boundarySQL string, args []any) {
	if write.Type == entities.GeofenceShapeCircle {
		point := write.Points[0]
		return "ST_SetSRID(ST_MakePoint(?, ?), 4326)::geography", "NULL", []any{point.Longitude, point.Latitude}
	}
	return "NULL", "ST_ForcePolygonCCW(ST_GeomFromText(?, 4326))::geography", []any{PolygonWKT(write.Points)}
}

// PolygonWKT serializa el anillo cerrado; PostGIS valida y orienta la geometría.
func PolygonWKT(points []Point) string {
	ring := make([]string, 0, len(points)+1)
	for _, point := range points {
		ring = append(ring, fmt.Sprintf("%.8f %.8f", point.Longitude, point.Latitude))
	}
	if len(points) > 0 && points[0] != points[len(points)-1] {
		first := points[0]
		ring = append(ring, fmt.Sprintf("%.8f %.8f", first.Longitude, first.Latitude))
	}
	return "POLYGON((" + strings.Join(ring, ", ") + "))"
}

func (r *geofenceRepository) Create(ctx context.Context, id, createdByID uuid.UUID, write GeofenceWrite) error {
	tenantID, ok := tenant.FromContext(ctx)
	if !ok {
		return tenant.ErrMissingTenant
	}
	centerSQL, boundarySQL, geometryArgs := geometryColumns(write)

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		args := []any{id, uuid.UUID(tenantID), write.Name, write.Description, write.Color, write.Type, write.Radius}
		args = append(args, geometryArgs...)
		args = append(args, createdByID)

		statement := `INSERT INTO geofences
			(id, tenant_id, name, description, color, type, radius, version, center, boundary, created_by_id, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 1, ` + centerSQL + `, ` + boundarySQL + `, ?, true, now(), now())`
		if err := tx.Exec(statement, args...).Error; err != nil {
			return translateWriteError(err)
		}
		return validateStoredGeometry(tx, id)
	})
}

func (r *geofenceRepository) Update(ctx context.Context, id uuid.UUID, write GeofenceWrite, geometryChanged bool) error {
	filter, filterArgs, err := tenant.SQLFilter(ctx, "tenant_id")
	if err != nil {
		return err
	}
	centerSQL, boundarySQL, geometryArgs := geometryColumns(write)

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		versionSQL := "version"
		if geometryChanged {
			versionSQL = "version + 1"
		}
		args := []any{write.Name, write.Description, write.Color, write.Type, write.Radius}
		args = append(args, geometryArgs...)
		args = append(args, id)
		args = append(args, filterArgs...)

		statement := `UPDATE geofences SET name = ?, description = ?, color = ?, type = ?, radius = ?,
			center = ` + centerSQL + `, boundary = ` + boundarySQL + `, version = ` + versionSQL + `, updated_at = now()
			WHERE id = ? AND deleted_at IS NULL` + filter
		result := tx.Exec(statement, args...)
		if result.Error != nil {
			return translateWriteError(result.Error)
		}
		if result.RowsAffected == 0 {
			return dto.ErrNotFound
		}
		return validateStoredGeometry(tx, id)
	})
}

func validateStoredGeometry(tx *gorm.DB, id uuid.UUID) error {
	var check struct {
		IsPolygon bool
		IsValid   bool
		Reason    string
		AreaKm2   float64
	}
	err := tx.Raw(`SELECT boundary IS NOT NULL AS is_polygon,
			COALESCE(ST_IsValid(boundary::geometry), true) AS is_valid,
			COALESCE(ST_IsValidReason(boundary::geometry), '') AS reason,
			COALESCE(ST_Area(boundary) / 1000000.0, 0) AS area_km2
		FROM geofences WHERE id = ?`, id).Scan(&check).Error
	if err != nil {
		return err
	}
	if !check.IsPolygon {
		return nil
	}
	if !check.IsValid {
		return fmt.Errorf("%w: %s", dto.ErrInvalidGeofence, check.Reason)
	}
	if check.AreaKm2 > dto.MaxPolygonAreaSquareKm {
		return fmt.Errorf("%w: el área supera %.0f km²", dto.ErrInvalidGeofence, dto.MaxPolygonAreaSquareKm)
	}
	return nil
}

func translateWriteError(err error) error {
	message := err.Error()
	switch {
	case strings.Contains(message, "ux_geofences_tenant_name"):
		return dto.ErrNameTaken
	case strings.Contains(message, "chk_geofences_geometry"):
		return fmt.Errorf("%w: la geometría no corresponde al tipo", dto.ErrInvalidGeofence)
	case strings.Contains(message, "parse error"), strings.Contains(message, "Geometry"), strings.Contains(message, "geometry"):
		return fmt.Errorf("%w: %s", dto.ErrInvalidGeofence, message)
	}
	return err
}

func (r *geofenceRepository) ChangeStatus(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).
		Model(&entities.Geofence{}).
		Where("id = ?", id).
		Update("status", gorm.Expr("NOT status"))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return dto.ErrNotFound
	}
	return nil
}

func (r *geofenceRepository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Where("id = ?", id).Delete(&entities.Geofence{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return dto.ErrNotFound
	}
	return nil
}

func (r *geofenceRepository) selectRecords(ctx context.Context, where string, args []any) ([]GeofenceRecord, error) {
	filter, filterArgs, err := tenant.SQLFilter(ctx, "g.tenant_id")
	if err != nil {
		return nil, err
	}

	statement := fmt.Sprintf(`SELECT g.id, g.tenant_id, g.name, g.description, g.color, g.type, g.radius, g.version, g.status,
			g.created_by_id, g.created_at, g.updated_at,
			COALESCE(ST_AsGeoJSON(CASE WHEN g.type = 'CIRCLE'
				THEN ST_Buffer(g.center, g.radius, %d)::geometry
				ELSE g.boundary::geometry END), '') AS geometry_json
		FROM geofences g
		WHERE g.deleted_at IS NULL %s%s
		ORDER BY g.name ASC`, circleSegmentsPerQuarter, where, filter)

	var rows []geofenceRow
	if err := r.db.WithContext(ctx).Raw(statement, append(args, filterArgs...)...).Scan(&rows).Error; err != nil {
		return nil, err
	}

	records := make([]GeofenceRecord, 0, len(rows))
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		records = append(records, row.toRecord())
		ids = append(ids, row.ID)
	}
	if len(ids) == 0 {
		return records, nil
	}

	var points []entities.GeofencePoint
	if err := r.db.WithContext(ctx).
		Where("geofence_id IN ?", ids).
		Order("geofence_id, sequence ASC").
		Find(&points).Error; err != nil {
		return nil, err
	}
	pointsByGeofence := make(map[uuid.UUID][]entities.GeofencePoint, len(ids))
	for _, point := range points {
		pointsByGeofence[point.GeofenceID] = append(pointsByGeofence[point.GeofenceID], point)
	}
	for index := range records {
		records[index].Points = pointsByGeofence[records[index].ID]
	}
	return records, nil
}

func (r *geofenceRepository) FindAll(ctx context.Context, includeInactive bool, owner *uuid.UUID) ([]GeofenceRecord, error) {
	where := ""
	if !includeInactive {
		where = "AND g.status = true"
	}
	where, args := scopeToOwner(where, nil, owner)
	return r.selectRecords(ctx, where, args)
}

// scopeToOwner limita la consulta a lo que creó el usuario; con owner nil (admin) no filtra.
func scopeToOwner(where string, args []any, owner *uuid.UUID) (string, []any) {
	if owner == nil {
		return where, args
	}
	return where + " AND g.created_by_id = ?", append(args, *owner)
}

func (r *geofenceRepository) FindByID(ctx context.Context, id uuid.UUID, owner *uuid.UUID) (GeofenceRecord, error) {
	where, args := scopeToOwner("AND g.id = ?", []any{id}, owner)
	records, err := r.selectRecords(ctx, where, args)
	if err != nil {
		return GeofenceRecord{}, err
	}
	if len(records) == 0 {
		return GeofenceRecord{}, dto.ErrNotFound
	}
	return records[0], nil
}

func (r *geofenceRepository) NameExists(ctx context.Context, name string, excludeID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&entities.Geofence{}).
		Where("lower(name) = lower(?) AND id <> ?", name, excludeID).
		Count(&count).Error
	return count > 0, err
}

func (r *geofenceRepository) Usage(ctx context.Context, id uuid.UUID) (dto.GeofenceUsage, error) {
	var usage dto.GeofenceUsage
	if err := r.db.WithContext(ctx).Model(&entities.Route{}).
		Where("checkpoint_geofence_id = ?", id).Count(&usage.Routes).Error; err != nil {
		return usage, err
	}
	err := r.db.WithContext(ctx).Model(&entities.AlarmRule{}).
		Where("geofence_id = ?", id).Count(&usage.Rules).Error
	return usage, err
}
