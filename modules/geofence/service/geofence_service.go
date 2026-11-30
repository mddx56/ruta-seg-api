package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	auditservice "github.com/Caknoooo/go-gin-clean-starter/modules/audit/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/geofence/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/geofence/repository"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/google/uuid"
	"github.com/samber/do"
)

var colorRegexp = regexp.MustCompile(dto.ColorPattern)

type GeofenceService interface {
	Create(ctx context.Context, req dto.GeofenceCreateRequest, who actor.Actor) (dto.GeofenceResponse, error)
	Update(ctx context.Context, req dto.GeofenceUpdateRequest, who actor.Actor) (dto.GeofenceResponse, error)
	ChangeStatus(ctx context.Context, id uuid.UUID, who actor.Actor) error
	Delete(ctx context.Context, id uuid.UUID, who actor.Actor) error
	FindAll(ctx context.Context, includeInactive bool, who actor.Actor) ([]dto.GeofenceResponse, error)
	FindByID(ctx context.Context, id uuid.UUID, who actor.Actor) (dto.GeofenceResponse, error)
}

type geofenceService struct {
	repo  repository.GeofenceRepository
	audit auditservice.ChangeLogService
}

func NewGeofenceService(injector *do.Injector) (GeofenceService, error) {
	audit, _ := do.Invoke[auditservice.ChangeLogService](injector)
	return &geofenceService{
		repo:  do.MustInvoke[repository.GeofenceRepository](injector),
		audit: audit,
	}, nil
}

func (s *geofenceService) Create(ctx context.Context, req dto.GeofenceCreateRequest, who actor.Actor) (dto.GeofenceResponse, error) {
	write := repository.GeofenceWrite{
		Name:        strings.TrimSpace(req.Name),
		Description: normalizeText(req.Description),
		Color:       req.Color,
		Type:        req.Type,
		Radius:      req.Radius,
		Points:      toPoints(req.Points),
	}
	if err := validateWrite(write); err != nil {
		return dto.GeofenceResponse{}, err
	}
	if err := s.ensureNameFree(ctx, write.Name, uuid.Nil); err != nil {
		return dto.GeofenceResponse{}, err
	}

	creator := who.UserID
	if who.ID() == nil {
		creator = uuid.Nil
	}
	id := uuid.New()
	if err := s.repo.Create(ctx, id, creator, write); err != nil {
		return dto.GeofenceResponse{}, err
	}

	created, err := s.repo.FindByID(ctx, id, nil)
	if err != nil {
		return dto.GeofenceResponse{}, err
	}
	s.record(ctx, who, id, entities.AuditActionCreate, nil, snapshot(created))
	return toResponse(created), nil
}

func (s *geofenceService) Update(ctx context.Context, req dto.GeofenceUpdateRequest, who actor.Actor) (dto.GeofenceResponse, error) {
	current, err := s.repo.FindByID(ctx, req.ID, who.OwnerScope())
	if err != nil {
		return dto.GeofenceResponse{}, err
	}

	write := repository.GeofenceWrite{
		Name:        current.Name,
		Description: current.Description,
		Color:       current.Color,
		Type:        current.Type,
		Radius:      current.Radius,
		Points:      recordPoints(current),
	}
	geometryChanged := false

	if name := strings.TrimSpace(req.Name); name != "" {
		write.Name = name
	}
	if req.Description != nil {
		write.Description = normalizeText(req.Description)
	}
	if req.Color != nil {
		write.Color = req.Color
	}
	if req.Type != "" && req.Type != write.Type {
		write.Type = req.Type
		geometryChanged = true
	}
	if req.Radius != nil {
		write.Radius = req.Radius
		geometryChanged = true
	}
	if req.Points != nil {
		write.Points = toPoints(req.Points)
		geometryChanged = true
	}
	if write.Type == entities.GeofenceShapePolygon {
		write.Radius = nil
	}

	if err := validateWrite(write); err != nil {
		return dto.GeofenceResponse{}, err
	}
	if err := s.ensureNameFree(ctx, write.Name, req.ID); err != nil {
		return dto.GeofenceResponse{}, err
	}
	if err := s.repo.Update(ctx, req.ID, write, geometryChanged); err != nil {
		return dto.GeofenceResponse{}, err
	}

	updated, err := s.repo.FindByID(ctx, req.ID, nil)
	if err != nil {
		return dto.GeofenceResponse{}, err
	}
	s.record(ctx, who, req.ID, entities.AuditActionUpdate, snapshot(current), snapshot(updated))
	return toResponse(updated), nil
}

func (s *geofenceService) ChangeStatus(ctx context.Context, id uuid.UUID, who actor.Actor) error {
	current, err := s.repo.FindByID(ctx, id, who.OwnerScope())
	if err != nil {
		return err
	}
	if err := s.repo.ChangeStatus(ctx, id); err != nil {
		return err
	}
	s.record(ctx, who, id, entities.AuditActionUpdate,
		map[string]any{"status": current.Status}, map[string]any{"status": !current.Status})
	return nil
}

func (s *geofenceService) Delete(ctx context.Context, id uuid.UUID, who actor.Actor) error {
	current, err := s.repo.FindByID(ctx, id, who.OwnerScope())
	if err != nil {
		return err
	}
	usage, err := s.repo.Usage(ctx, id)
	if err != nil {
		return err
	}
	if usage.Routes > 0 || usage.Rules > 0 {
		return fmt.Errorf("%w: %d rutas y %d reglas la usan", dto.ErrInUse, usage.Routes, usage.Rules)
	}
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.record(ctx, who, id, entities.AuditActionDelete, snapshot(current), nil)
	return nil
}

func (s *geofenceService) FindAll(ctx context.Context, includeInactive bool, who actor.Actor) ([]dto.GeofenceResponse, error) {
	records, err := s.repo.FindAll(ctx, includeInactive, who.OwnerScope())
	if err != nil {
		return nil, err
	}
	responses := make([]dto.GeofenceResponse, 0, len(records))
	for _, record := range records {
		responses = append(responses, toResponse(record))
	}
	return responses, nil
}

func (s *geofenceService) FindByID(ctx context.Context, id uuid.UUID, who actor.Actor) (dto.GeofenceResponse, error) {
	record, err := s.repo.FindByID(ctx, id, who.OwnerScope())
	if err != nil {
		return dto.GeofenceResponse{}, err
	}
	return toResponse(record), nil
}

func (s *geofenceService) ensureNameFree(ctx context.Context, name string, excludeID uuid.UUID) error {
	taken, err := s.repo.NameExists(ctx, name, excludeID)
	if err != nil {
		return err
	}
	if taken {
		return dto.ErrNameTaken
	}
	return nil
}

func (s *geofenceService) record(ctx context.Context, who actor.Actor, id uuid.UUID, action entities.AuditAction, before, after map[string]any) {
	if s.audit == nil {
		return
	}
	s.audit.Record(ctx, auditservice.Entry{
		Actor:    who,
		Entity:   auditservice.EntityGeofence,
		EntityID: id,
		Action:   action,
		Before:   before,
		After:    after,
	})
}

func snapshot(record repository.GeofenceRecord) map[string]any {
	return map[string]any{
		"name":    record.Name,
		"type":    record.Type,
		"radius":  record.Radius,
		"version": record.Version,
		"status":  record.Status,
		"points":  len(record.Points),
	}
}

func normalizeText(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func toPoints(requests []dto.GeofencePointRequest) []repository.Point {
	ordered := make([]dto.GeofencePointRequest, len(requests))
	copy(ordered, requests)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Sequence < ordered[j].Sequence })

	points := make([]repository.Point, 0, len(ordered))
	for _, request := range ordered {
		points = append(points, repository.Point{Latitude: request.Latitude, Longitude: request.Longitude})
	}
	return points
}

func recordPoints(record repository.GeofenceRecord) []repository.Point {
	points := make([]repository.Point, 0, len(record.Points))
	for _, point := range record.Points {
		points = append(points, repository.Point{Latitude: point.Latitude, Longitude: point.Longitude})
	}
	return points
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", dto.ErrInvalidGeofence, fmt.Sprintf(format, args...))
}

// validateWrite revisa solo lo que no necesita geometría; la validez espacial la decide PostGIS al guardar.
func validateWrite(write repository.GeofenceWrite) error {
	if write.Name == "" {
		return invalid("el nombre es requerido")
	}
	if len([]rune(write.Name)) > dto.MaxNameLength {
		return invalid("el nombre supera %d caracteres", dto.MaxNameLength)
	}
	if write.Color != nil && !colorRegexp.MatchString(*write.Color) {
		return invalid("el color debe tener formato #RRGGBB")
	}
	for _, point := range write.Points {
		if math.IsNaN(point.Latitude) || math.IsNaN(point.Longitude) ||
			point.Latitude < -90 || point.Latitude > 90 ||
			point.Longitude < -180 || point.Longitude > 180 {
			return invalid("coordenadas fuera de rango")
		}
	}

	switch write.Type {
	case entities.GeofenceShapeCircle:
		if write.Radius == nil || *write.Radius <= 0 || *write.Radius > dto.MaxRadiusMeters {
			return invalid("el radio debe estar entre 0 y %.0f metros", dto.MaxRadiusMeters)
		}
		if len(write.Points) != 1 {
			return invalid("un círculo requiere exactamente un punto (el centro)")
		}
	case entities.GeofenceShapePolygon:
		if len(write.Points) < dto.MinPolygonVertices || len(write.Points) > dto.MaxPolygonVertices {
			return invalid("un polígono requiere entre %d y %d vértices", dto.MinPolygonVertices, dto.MaxPolygonVertices)
		}
	default:
		return invalid("tipo desconocido")
	}
	return nil
}

func toResponse(record repository.GeofenceRecord) dto.GeofenceResponse {
	points := make([]dto.GeofencePointResponse, 0, len(record.Points))
	for _, point := range record.Points {
		points = append(points, dto.GeofencePointResponse{
			ID:        point.ID,
			Latitude:  point.Latitude,
			Longitude: point.Longitude,
			Sequence:  point.Sequence,
		})
	}

	var geometry json.RawMessage
	if record.GeometryJSON != "" {
		geometry = json.RawMessage(record.GeometryJSON)
	}

	return dto.GeofenceResponse{
		ID:          record.ID,
		Name:        record.Name,
		Description: record.Description,
		Color:       record.Color,
		Type:        record.Type,
		Radius:      record.Radius,
		Version:     record.Version,
		Points:      points,
		Geometry:    geometry,
		CreatedByID: record.CreatedByID,
		CreatedAt:   record.CreatedAt,
		Status:      record.Status,
	}
}
