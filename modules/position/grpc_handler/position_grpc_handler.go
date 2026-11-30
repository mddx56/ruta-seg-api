package grpc_handler

import (
	"context"
	"encoding/json"
	"log"
	"time"

	alarmengine "github.com/Caknoooo/go-gin-clean-starter/modules/alarm_engine"
	lapservice "github.com/Caknoooo/go-gin-clean-starter/modules/lap/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/position/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/position/service"
	pb "github.com/Caknoooo/go-gin-clean-starter/pkg/pb/position_proto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	providerWS "github.com/Caknoooo/go-gin-clean-starter/providers/websocket"
	"github.com/google/uuid"
)

// AlarmSubmitter recibe cada posición para evaluar las reglas de alarma sin bloquear la ingesta.
type AlarmSubmitter interface {
	Submit(position alarmengine.Position)
}

type PositionGRPCHandler struct {
	pb.UnimplementedPositionServiceServer
	positionService service.PositionService
	wsService       providerWS.WebsocketService
	lapService      lapservice.LapService
	ownerResolver   service.DeviceOwnerResolver
	alarms          AlarmSubmitter
}

func NewPositionGRPCHandler(s service.PositionService, wsSvc providerWS.WebsocketService, lapSvc lapservice.LapService, resolver service.DeviceOwnerResolver, alarms AlarmSubmitter) *PositionGRPCHandler {
	return &PositionGRPCHandler{
		positionService: s,
		wsService:       wsSvc,
		lapService:      lapSvc,
		ownerResolver:   resolver,
		alarms:          alarms,
	}
}

type broadcastAttrs struct {
	battery    *float64
	ignition   *bool
	satellites *int
}

func extractBroadcastAttributes(raw *string) broadcastAttrs {
	if raw == nil {
		return broadcastAttrs{}
	}
	attrs := struct {
		Battery    *float64 `json:"battery"`
		Ignition   *bool    `json:"ignition"`
		Satellites *int     `json:"satellites"`
	}{}
	_ = json.Unmarshal([]byte(*raw), &attrs)
	return broadcastAttrs{
		battery:    attrs.Battery,
		ignition:   attrs.Ignition,
		satellites: attrs.Satellites,
	}
}

func (h *PositionGRPCHandler) SavePosition(ctx context.Context, req *pb.SavePositionRequest) (*pb.SavePositionResponse, error) {
	// Parse attributes from string to *string if not empty
	var attributes *string
	if req.Attributes != "" {
		attrs := req.Attributes
		attributes = &attrs
	}

	deviceTime := time.Unix(req.DeviceTime, 0)

	createReq := dto.PositionCreateRequest{
		Imei:       req.Imei,
		DeviceTime: deviceTime,
		Latitude:   req.Latitude,
		Longitude:  req.Longitude,
		Speed:      int(req.Speed),
		Course:     int(req.Course),
		Attributes: attributes,
	}

	result, err := h.positionService.Create(ctx, createReq)
	if err != nil {
		log.Printf("[position-grpc] no se pudo guardar la posición de %s: %v", req.Imei, err)
		return &pb.SavePositionResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	h.broadcastAndEvaluate(req.Imei, attributes, result)

	return &pb.SavePositionResponse{
		Success: true,
		Message: "Posición guardada exitosamente",
	}, nil
}

// broadcastAndEvaluate resuelve el dueño (con caché) y notifica en background, sin demorar la respuesta gRPC.
func (h *PositionGRPCHandler) broadcastAndEvaluate(imei string, attributes *string, result dto.PositionResponse) {
	if h.wsService == nil && h.lapService == nil && h.alarms == nil {
		return
	}

	go func() {
		ctx := context.Background()
		owner, found := h.ownerResolver.Resolve(ctx, imei)

		if h.wsService != nil {
			var userIDs []string
			var vehicleID string
			if found {
				userIDs = []string{owner.UserID}
				vehicleID = owner.VehicleID.String()
			}
			parsedAttrs := extractBroadcastAttributes(attributes)
			h.wsService.BroadcastPosition(owner.TenantText(), userIDs, providerWS.DevicePositionData{
				IMEI:       result.Imei,
				VehicleID:  vehicleID,
				Latitude:   result.Latitude,
				Longitude:  result.Longitude,
				Speed:      result.Speed,
				Course:     result.Course,
				DeviceTime: result.DeviceTime,
				ServerTime: result.ServerTime,
				Battery:    parsedAttrs.battery,
				Ignition:   parsedAttrs.ignition,
				Satellites: parsedAttrs.satellites,
			})
		}

		if found && h.alarms != nil {
			if userID, err := uuid.Parse(owner.UserID); err == nil {
				h.alarms.Submit(alarmengine.Position{
					IMEI:      imei,
					TenantID:  owner.TenantID,
					VehicleID: owner.VehicleID,
					UserID:    userID,
					Latitude:  result.Latitude,
					Longitude: result.Longitude,
					Speed:     float64(result.Speed),
					At:        result.DeviceTime,
				})
			}
		}

		if found && h.lapService != nil {
			if err := h.lapService.EvaluatePosition(tenant.WithTenant(ctx, owner.TenantID), owner.VehicleID, result.Latitude, result.Longitude, result.Speed, result.DeviceTime); err != nil {
				log.Printf("[lap-engine] error evaluando posición del vehículo %s: %v", owner.VehicleID, err)
			}
		}
	}()
}
