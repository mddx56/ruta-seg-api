package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_type/dto"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type listService struct{ items []dto.VehicleTypeResponse }

func (s *listService) Create(context.Context, dto.VehicleTypeCreateRequest) (dto.VehicleTypeResponse, error) {
	return dto.VehicleTypeResponse{}, dto.ErrInvalidColor
}
func (s *listService) Update(context.Context, dto.VehicleTypeUpdateRequest) (dto.VehicleTypeResponse, error) {
	return dto.VehicleTypeResponse{}, dto.ErrInvalidIcon
}
func (s *listService) ChangeStatus(context.Context, uuid.UUID) error { return nil }
func (s *listService) FindAll(context.Context) ([]dto.VehicleTypeResponse, error) {
	return s.items, nil
}
func (s *listService) FindByID(context.Context, uuid.UUID) (dto.VehicleTypeResponse, error) {
	return dto.VehicleTypeResponse{}, nil
}
func (s *listService) FindByCode(context.Context, string) (dto.VehicleTypeResponse, error) {
	return dto.VehicleTypeResponse{}, nil
}

func performRequest(handler gin.HandlerFunc, method, ifNoneMatch, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	request := httptest.NewRequest(method, "/api/vehicle-types", nil)
	if body != "" {
		request = httptest.NewRequest(method, "/api/vehicle-types", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
	}
	if ifNoneMatch != "" {
		request.Header.Set("If-None-Match", ifNoneMatch)
	}
	context.Request = request
	handler(context)
	return recorder
}

func TestFindAllRevalidatesWithETag(t *testing.T) {
	service := &listService{items: []dto.VehicleTypeResponse{{ID: uuid.New(), TypeName: "Bus", Color: "#2563EB"}}}
	handler := &vehicleTypeController{service: service}

	first := performRequest(handler.FindAll, http.MethodGet, "", "")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" {
		t.Fatalf("primera lectura: %d, ETag %q", first.Code, etag)
	}
	if first.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("Cache-Control inesperado: %q", first.Header().Get("Cache-Control"))
	}

	same := performRequest(handler.FindAll, http.MethodGet, etag, "")
	if same.Code != http.StatusNotModified || same.Body.Len() != 0 {
		t.Fatalf("con el mismo ETag se esperaba 304 sin cuerpo: %d, %d bytes", same.Code, same.Body.Len())
	}

	service.items[0].Color = "#FF0000"
	changed := performRequest(handler.FindAll, http.MethodGet, etag, "")
	if changed.Code != http.StatusOK || changed.Header().Get("ETag") == etag {
		t.Fatalf("un cambio debe invalidar el ETag: %d", changed.Code)
	}
}

func TestInvalidIconOrColorIsABadRequest(t *testing.T) {
	handler := &vehicleTypeController{service: &listService{}}

	create := performRequest(handler.Create, http.MethodPost, "", `{"name":"Bus","color":"rojo"}`)
	if create.Code != http.StatusBadRequest {
		t.Fatalf("crear con color inválido: %d", create.Code)
	}
}
