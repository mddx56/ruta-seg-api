package grpc_handler

import (
	"context"

	"github.com/Caknoooo/go-gin-clean-starter/modules/device/service"
	tenantService "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	pb "github.com/Caknoooo/go-gin-clean-starter/pkg/pb/device_proto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
)

type DeviceGRPCHandler struct {
	pb.UnimplementedDeviceServiceServer
	deviceService service.DeviceService
	tenants       tenantService.TenantService
}

func NewDeviceGRPCHandler(s service.DeviceService, tenants tenantService.TenantService) *DeviceGRPCHandler {
	return &DeviceGRPCHandler{deviceService: s, tenants: tenants}
}

func (h *DeviceGRPCHandler) ListDevicesSimple(ctx context.Context, req *pb.ListDevicesRequest) (*pb.ListDevicesResponse, error) {
	ctx = tenant.WithPlatformScope(ctx)
	devices, err := h.deviceService.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	slugs, err := h.activeSlugs(ctx)
	if err != nil {
		return nil, err
	}

	var pbDevices []*pb.DeviceItem
	for _, dev := range devices {
		slug, active := slugs[dev.TenantID]
		if !active {
			continue
		}

		simPhone := ""
		if dev.SimPhoneNumber != nil {
			simPhone = *dev.SimPhoneNumber
		}

		item := &pb.DeviceItem{
			Imei:           dev.IMEI,
			Model:          dev.Model,
			SimPhoneNumber: simPhone,
			Status:         dev.Status,
			TenantSlug:     slug,
		}
		if vehicle := dev.ActiveVehicle; vehicle != nil {
			item.Plate = vehicle.Placa
			if vehicle.User != nil {
				item.UserId = vehicle.User.ID.String()
			}
			if vehicle.Model != nil {
				item.VehicleModel = vehicle.Model.ModelName
				if vehicle.Model.Make != nil {
					item.VehicleMake = vehicle.Model.Make.MakeName
				}
			}
		}
		pbDevices = append(pbDevices, item)
	}

	return &pb.ListDevicesResponse{Devices: pbDevices}, nil
}

func (h *DeviceGRPCHandler) ListTenants(ctx context.Context, req *pb.ListTenantsRequest) (*pb.ListTenantsResponse, error) {
	rows, err := h.tenants.Active(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.TenantItem, 0, len(rows))
	for _, row := range rows {
		apiKey := ""
		if row.NotificationsAPIKey != nil {
			apiKey = *row.NotificationsAPIKey
		}
		items = append(items, &pb.TenantItem{Slug: row.Slug, NotificationsApiKey: apiKey})
	}
	return &pb.ListTenantsResponse{Tenants: items}, nil
}

// activeSlugs: los equipos de un tenant deshabilitado no se reportan, así el socket los rechaza.
func (h *DeviceGRPCHandler) activeSlugs(ctx context.Context) (map[uuid.UUID]string, error) {
	rows, err := h.tenants.Active(ctx)
	if err != nil {
		return nil, err
	}
	slugs := make(map[uuid.UUID]string, len(rows))
	for _, row := range rows {
		slugs[row.ID] = row.Slug
	}
	return slugs, nil
}

func (h *DeviceGRPCHandler) CheckIMEIExists(ctx context.Context, req *pb.CheckIMEIRequest) (*pb.CheckIMEIResponse, error) {
	ctx = tenant.WithPlatformScope(ctx)
	_, err := h.deviceService.FindByIMEI(ctx, req.Imei)
	return &pb.CheckIMEIResponse{Exists: err == nil}, nil
}

func (h *DeviceGRPCHandler) BatchCheckIMEIs(ctx context.Context, req *pb.BatchCheckIMEIsRequest) (*pb.BatchCheckIMEIsResponse, error) {
	ctx = tenant.WithPlatformScope(ctx)
	found := make([]string, 0)
	for _, imei := range req.Imeis {
		if _, err := h.deviceService.FindByIMEI(ctx, imei); err == nil {
			found = append(found, imei)
		}
	}
	return &pb.BatchCheckIMEIsResponse{Found: found}, nil
}
