package grpc_handler

import (
	"context"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/service"
	posService "github.com/Caknoooo/go-gin-clean-starter/modules/position/service"
	tenantService "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	pb "github.com/Caknoooo/go-gin-clean-starter/pkg/pb/notification_proto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
)

type NotificationGRPCHandler struct {
	pb.UnimplementedNotificationServiceServer
	notifications service.NotificationCenterService
	owners        posService.DeviceOwnerResolver
	tenants       tenantService.TenantService
}

func NewNotificationGRPCHandler(notifications service.NotificationCenterService, owners posService.DeviceOwnerResolver, tenants tenantService.TenantService) *NotificationGRPCHandler {
	return &NotificationGRPCHandler{notifications: notifications, owners: owners, tenants: tenants}
}

// NotifyDeviceEvent: el IMEI define el tenant; un equipo sin instalación activa no tiene a quién notificar.
func (h *NotificationGRPCHandler) NotifyDeviceEvent(ctx context.Context, req *pb.NotifyDeviceEventRequest) (*pb.NotifyDeviceEventResponse, error) {
	owner, found := h.owners.Resolve(ctx, req.GetImei())
	response := &pb.NotifyDeviceEventResponse{}
	if owner.TenantID != uuid.Nil {
		if current, err := h.tenants.ByID(ctx, owner.TenantID); err == nil {
			response.TenantSlug = current.Slug
		}
	}
	userID, err := uuid.Parse(owner.UserID)
	if !found || err != nil {
		response.SkippedReason = dto.SkippedNoOwner
		return response, nil
	}
	response.UserId = owner.UserID

	occurredAt := time.Now()
	if req.GetOccurredAt() > 0 {
		occurredAt = time.Unix(req.GetOccurredAt(), 0)
	}

	result, err := h.notifications.NotifyDeviceEvent(tenant.WithTenant(ctx, owner.TenantID), dto.DeviceEventInput{
		UserID:     userID,
		VehicleID:  owner.VehicleID,
		Code:       req.GetCode(),
		Data:       req.GetData(),
		OccurredAt: occurredAt,
	})
	if err != nil {
		return nil, err
	}

	response.Saved = result.Saved
	response.SkippedReason = result.SkippedReason
	response.PushSent = result.PushSent
	response.PushError = result.PushError
	return response, nil
}
