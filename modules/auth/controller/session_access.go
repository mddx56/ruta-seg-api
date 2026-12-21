package controller

import (
	"context"
	"log"

	authDto "github.com/Caknoooo/go-gin-clean-starter/modules/auth/dto"
	deviceService "github.com/Caknoooo/go-gin-clean-starter/modules/device/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/authz"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/samber/do"
)

const tenantScope = "tenant"

// attachSession agrega a la respuesta de sesión lo que el cliente necesita para arrancar: sus permisos y,
// en el login, sus vehículos con la misma estructura del monitoreo. Un fallo aquí no tumba el login:
// el cliente puede pedir GET /api/devices/categories por su cuenta.
func (c *authController) attachSession(ctx *gin.Context, result *authDto.TokenResponse, withVehicles bool) {
	authorizer := authz.Default()
	userID, userErr := uuid.Parse(result.User.ID)
	tenantID, tenantErr := uuid.Parse(result.TenantID)
	if authorizer == nil || userErr != nil || tenantErr != nil {
		return
	}

	client := authz.Client(result.Client)
	requestContext := tenant.WithTenant(ctx.Request.Context(), tenantID)

	access, err := authorizer.Access(requestContext, userID, tenantID, client)
	if err != nil {
		log.Printf("[auth] no se pudo armar el acceso de la sesión: %v", err)
		return
	}
	result.Access = &access

	if !withVehicles {
		return
	}
	scope, canMonitor := access.Allows(authz.MonitoringPermission(client))
	if !canMonitor {
		return
	}
	c.attachVehicles(requestContext, result, scope == tenantScope)
}

func (c *authController) attachVehicles(ctx context.Context, result *authDto.TokenResponse, seesWholeTenant bool) {
	devices, err := do.Invoke[deviceService.DeviceService](c.injector)
	if err != nil {
		return
	}
	vehicles, err := devices.GetCategorizedDevices(ctx, result.User.ID, seesWholeTenant)
	if err != nil {
		log.Printf("[auth] no se pudieron cargar los vehículos de la sesión: %v", err)
		return
	}
	result.Vehicles = vehicles
}
