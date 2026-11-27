package service

import (
	"context"
	"sync"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	redisProvider "github.com/Caknoooo/go-gin-clean-starter/providers/redis"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// unassignedTenantTTL acota cuánto se recuerda el tenant de un IMEI sin
// instalación activa (cada posición lo consulta; un IMEI no cambia de tenant).
const unassignedTenantTTL = 15 * time.Minute

// DeviceOwner identifica al vehículo, usuario y tenant dueños de un IMEI.
type DeviceOwner struct {
	VehicleID uuid.UUID
	UserID    string
	TenantID  uuid.UUID
}

// TenantText devuelve el tenant como string, "" si el IMEI no está registrado.
func (o DeviceOwner) TenantText() string {
	if o.TenantID == uuid.Nil {
		return ""
	}
	return o.TenantID.String()
}

// DeviceOwnerResolver resuelve IMEI -> vehículo/usuario/tenant, con caché de por medio.
type DeviceOwnerResolver interface {
	// Resolve devuelve found=false si el IMEI no tiene instalación activa; aun así
	// owner.TenantID viene cargado si el dispositivo está registrado, para que los
	// admins de su tenant sigan viendo equipos sin asignar.
	Resolve(ctx context.Context, imei string) (DeviceOwner, bool)
}

type deviceOwnerResolver struct {
	db    *gorm.DB
	cache redisProvider.DeviceOwnerCache // puede ser nil si Redis no está disponible

	unassigned sync.Map // imei -> unassignedTenant
}

type unassignedTenant struct {
	tenantID  uuid.UUID
	expiresAt time.Time
}

func NewDeviceOwnerResolver(db *gorm.DB, cache redisProvider.DeviceOwnerCache) DeviceOwnerResolver {
	return &deviceOwnerResolver{db: db, cache: cache}
}

type deviceOwnerRow struct {
	VehicleID uuid.UUID
	UserID    string
	TenantID  uuid.UUID
}

// Resolve corre en scope de plataforma: lo llaman la ingesta de posiciones y el
// WebSocket, que no tienen tenant propio; el IMEI es global y define el tenant.
func (r *deviceOwnerResolver) Resolve(ctx context.Context, imei string) (DeviceOwner, bool) {
	if r.cache != nil {
		if cached, ok := r.cache.Get(ctx, imei); ok {
			vehicleID, vehicleErr := uuid.Parse(cached.VehicleID)
			tenantID, tenantErr := uuid.Parse(cached.TenantID)
			// Entradas cacheadas antes de la multi-tenencia no traen tenant: se releen.
			if vehicleErr == nil && tenantErr == nil {
				return DeviceOwner{VehicleID: vehicleID, UserID: cached.UserID, TenantID: tenantID}, true
			}
		}
	}

	platformDB := r.db.WithContext(tenant.WithPlatformScope(ctx))

	var row deviceOwnerRow
	err := platformDB.
		Table("device_installations").
		Select("vehicles.id AS vehicle_id, vehicles.user_id AS user_id, device_installations.tenant_id AS tenant_id").
		Joins("JOIN vehicles ON vehicles.id = device_installations.vehicle_id").
		Where("device_installations.imei = ? AND device_installations.removed_at IS NULL AND device_installations.status = ?", imei, true).
		Limit(1).
		Take(&row).Error
	if err != nil {
		return DeviceOwner{TenantID: r.unassignedTenant(platformDB, imei)}, false
	}

	owner := DeviceOwner{VehicleID: row.VehicleID, UserID: row.UserID, TenantID: row.TenantID}
	if r.cache != nil {
		// Best-effort: si falla el cacheo, el próximo Resolve vuelve a golpear la DB.
		_ = r.cache.Set(ctx, imei, redisProvider.DeviceOwner{
			VehicleID: owner.VehicleID.String(),
			UserID:    owner.UserID,
			TenantID:  owner.TenantID.String(),
		})
	}
	return owner, true
}

func (r *deviceOwnerResolver) unassignedTenant(platformDB *gorm.DB, imei string) uuid.UUID {
	if cached, ok := r.unassigned.Load(imei); ok {
		entry := cached.(unassignedTenant)
		if time.Now().Before(entry.expiresAt) {
			return entry.tenantID
		}
	}

	var tenantID uuid.UUID
	if err := platformDB.Table("devices").Select("tenant_id").Where("imei = ?", imei).Limit(1).Scan(&tenantID).Error; err != nil {
		return uuid.Nil
	}
	r.unassigned.Store(imei, unassignedTenant{tenantID: tenantID, expiresAt: time.Now().Add(unassignedTenantTTL)})
	return tenantID
}
