package migrations

import (
	"fmt"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/database"
	"gorm.io/gorm"
)

const geofencePointsView = `
CREATE OR REPLACE VIEW geofence_points AS
SELECT md5(g.id::text || ':1')::uuid AS id,
       g.id AS geofence_id,
       ST_Y(g.center::geometry) AS latitude,
       ST_X(g.center::geometry) AS longitude,
       1 AS sequence
FROM geofences g
WHERE g.type = 'CIRCLE' AND g.center IS NOT NULL AND g.deleted_at IS NULL
UNION ALL
SELECT md5(g.id::text || ':' || d.path[1]::text)::uuid,
       g.id,
       ST_Y(d.geom),
       ST_X(d.geom),
       d.path[1]
FROM geofences g
CROSS JOIN LATERAL ST_DumpPoints(ST_ExteriorRing(g.boundary::geometry)) AS d
WHERE g.type = 'POLYGON' AND g.boundary IS NOT NULL AND g.deleted_at IS NULL
  AND d.path[1] < ST_NPoints(ST_ExteriorRing(g.boundary::geometry))`

const backfillCircles = `
UPDATE geofences g
SET center = ST_SetSRID(ST_MakePoint(p.longitude, p.latitude), 4326)::geography
FROM (SELECT DISTINCT ON (geofence_id) geofence_id, latitude, longitude
      FROM geofence_points_legacy ORDER BY geofence_id, sequence) p
WHERE p.geofence_id = g.id AND g.type = 'CIRCLE' AND g.center IS NULL`

const backfillPolygons = `
WITH lines AS (
    SELECT geofence_id,
           ST_SetSRID(ST_MakeLine(ST_MakePoint(longitude, latitude) ORDER BY sequence), 4326) AS geom,
           count(*) AS total
    FROM geofence_points_legacy GROUP BY geofence_id
)
UPDATE geofences g
SET boundary = ST_ForcePolygonCCW(ST_MakePolygon(
        CASE WHEN ST_IsClosed(l.geom) THEN l.geom ELSE ST_AddPoint(l.geom, ST_StartPoint(l.geom)) END))::geography
FROM lines l
WHERE l.geofence_id = g.id AND g.type = 'POLYGON' AND g.boundary IS NULL AND l.total >= 3
  AND (NOT ST_IsClosed(l.geom) OR l.total >= 4)`

func init() {
	database.RegisterMigration("20261130100000_geofences_postgis", Up20261130100000GeofencesPostgis, Down20261130100000GeofencesPostgis)
}

func Up20261130100000GeofencesPostgis(db *gorm.DB) error {
	expand := []string{
		`CREATE EXTENSION IF NOT EXISTS postgis`,
		`ALTER TABLE geofences ADD COLUMN IF NOT EXISTS description text`,
		`ALTER TABLE geofences ADD COLUMN IF NOT EXISTS color varchar(9)`,
		`ALTER TABLE geofences ADD COLUMN IF NOT EXISTS version integer NOT NULL DEFAULT 1`,
		`ALTER TABLE geofences ADD COLUMN IF NOT EXISTS deleted_at timestamptz`,
		`ALTER TABLE geofences ADD COLUMN IF NOT EXISTS center geography(Point,4326)`,
		`ALTER TABLE geofences ADD COLUMN IF NOT EXISTS boundary geography(Polygon,4326)`,
	}
	for _, statement := range expand {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("expandiendo geofences: %w", err)
		}
	}

	relkind, err := relationKind(db, "geofence_points")
	if err != nil {
		return err
	}
	if relkind == "r" {
		if err := db.Exec(`ALTER TABLE geofence_points RENAME TO geofence_points_legacy`).Error; err != nil {
			return fmt.Errorf("renombrando geofence_points: %w", err)
		}
	}

	if err := backfillGeofences(db); err != nil {
		return err
	}

	constraints := []string{
		`UPDATE geofences SET radius = NULL WHERE type = 'POLYGON' AND radius IS NOT NULL`,
		`DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_geofences_geometry') THEN
				ALTER TABLE geofences ADD CONSTRAINT chk_geofences_geometry CHECK (
					(type = 'CIRCLE' AND center IS NOT NULL AND boundary IS NULL AND radius > 0 AND radius <= 50000)
					OR (type = 'POLYGON' AND boundary IS NOT NULL AND center IS NULL AND radius IS NULL)
				);
			END IF;
		END $$`,
		`CREATE INDEX IF NOT EXISTS idx_geofences_center ON geofences USING gist (center)`,
		`CREATE INDEX IF NOT EXISTS idx_geofences_boundary ON geofences USING gist (boundary)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_geofences_tenant_name ON geofences (tenant_id, lower(name)) WHERE deleted_at IS NULL`,
		geofencePointsView,
	}
	for _, statement := range constraints {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("aplicando restricciones de geofences: %w", err)
		}
	}
	return nil
}

func backfillGeofences(db *gorm.DB) error {
	legacy, err := relationKind(db, "geofence_points_legacy")
	if err != nil {
		return err
	}
	if legacy != "r" {
		return nil
	}

	var total int64
	if err := db.Raw(`SELECT count(*) FROM geofences WHERE center IS NULL AND boundary IS NULL`).Scan(&total).Error; err != nil {
		return err
	}
	if total == 0 {
		return nil
	}

	for _, statement := range []string{backfillCircles, backfillPolygons} {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("migrando geometrías de geofences: %w", err)
		}
	}

	var invalid []string
	if err := db.Raw(`SELECT id::text FROM geofences
		WHERE (center IS NULL AND boundary IS NULL)
		   OR (boundary IS NOT NULL AND NOT ST_IsValid(boundary::geometry))`).Scan(&invalid).Error; err != nil {
		return err
	}
	if len(invalid) > 0 {
		return fmt.Errorf("geocercas sin geometría válida tras la migración: %s", strings.Join(invalid, ", "))
	}
	return nil
}

func relationKind(db *gorm.DB, name string) (string, error) {
	var kind string
	err := db.Raw(`SELECT COALESCE((SELECT relkind::text FROM pg_class
		WHERE relname = ? AND relnamespace = 'public'::regnamespace), '')`, name).Scan(&kind).Error
	return kind, err
}

func Down20261130100000GeofencesPostgis(db *gorm.DB) error {
	statements := []string{
		`DROP VIEW IF EXISTS geofence_points`,
		`DO $$ BEGIN
			IF to_regclass('public.geofence_points_legacy') IS NOT NULL THEN
				ALTER TABLE geofence_points_legacy RENAME TO geofence_points;
			END IF;
		END $$`,
		`ALTER TABLE geofences DROP CONSTRAINT IF EXISTS chk_geofences_geometry`,
		`DROP INDEX IF EXISTS ux_geofences_tenant_name`,
		`DROP INDEX IF EXISTS idx_geofences_center`,
		`DROP INDEX IF EXISTS idx_geofences_boundary`,
		`ALTER TABLE geofences DROP COLUMN IF EXISTS center`,
		`ALTER TABLE geofences DROP COLUMN IF EXISTS boundary`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}
