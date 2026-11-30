package grpc_server

import (
	"log"
	"net"

	"github.com/Caknoooo/go-gin-clean-starter/modules/device/grpc_handler"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device/service"
	notificationCenterHandler "github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/grpc_handler"
	notificationCenterService "github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/service"
	tenantService "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"

	lap_service "github.com/Caknoooo/go-gin-clean-starter/modules/lap/service"
	pos_handler "github.com/Caknoooo/go-gin-clean-starter/modules/position/grpc_handler"
	pos_service "github.com/Caknoooo/go-gin-clean-starter/modules/position/service"

	pbDevice "github.com/Caknoooo/go-gin-clean-starter/pkg/pb/device_proto"
	pbNotification "github.com/Caknoooo/go-gin-clean-starter/pkg/pb/notification_proto"
	pbPosition "github.com/Caknoooo/go-gin-clean-starter/pkg/pb/position_proto"

	providerWS "github.com/Caknoooo/go-gin-clean-starter/providers/websocket"
	"google.golang.org/grpc"
)

func StartGRPCServer(devService service.DeviceService, tenants tenantService.TenantService, notificationCenter notificationCenterService.NotificationCenterService, posService pos_service.PositionService, wsService providerWS.WebsocketService, lapService lap_service.LapService, ownerResolver pos_service.DeviceOwnerResolver, alarms pos_handler.AlarmSubmitter, port string) {
	lis, err := net.Listen("tcp", port)
	if err != nil {
		log.Fatalf("failed to listen on port %s: %v", port, err)
	}

	grpcServer := grpc.NewServer()

	// Inicializar Handlers
	devHandler := grpc_handler.NewDeviceGRPCHandler(devService, tenants)
	positionHandler := pos_handler.NewPositionGRPCHandler(posService, wsService, lapService, ownerResolver, alarms)
	notificationHandler := notificationCenterHandler.NewNotificationGRPCHandler(notificationCenter, ownerResolver, tenants)

	// Registrar Servicios
	pbDevice.RegisterDeviceServiceServer(grpcServer, devHandler)
	pbPosition.RegisterPositionServiceServer(grpcServer, positionHandler)
	pbNotification.RegisterNotificationServiceServer(grpcServer, notificationHandler)

	log.Printf("Starting gRPC server on %s", port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve gRPC: %v", err)
	}
}
