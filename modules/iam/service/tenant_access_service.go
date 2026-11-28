package service

import (
	"context"
	"sort"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TenantAccessService interface {
	Get(ctx context.Context, tenantID uuid.UUID) (dto.TenantAccess, *dto.Error)
	Update(ctx context.Context, actor dto.Actor, tenantID uuid.UUID, req dto.TenantAccessUpdate) (dto.TenantAccessResult, *dto.Error)
	Copy(ctx context.Context, actor dto.Actor, tenantID uuid.UUID, req dto.TenantAccessCopyRequest) (dto.TenantAccessResult, *dto.Error)
}

type tenantAccessService struct {
	base
}

func NewTenantAccessService(injector *do.Injector) (TenantAccessService, error) {
	return &tenantAccessService{base{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}}, nil
}

func (s *tenantAccessService) tenantExists(ctx context.Context, tenantID uuid.UUID) *dto.Error {
	var count int64
	if err := s.platformDB(ctx).Model(&entities.Tenant{}).Where("id = ?", tenantID).Count(&count).Error; err != nil {
		return internal(err)
	}
	if count == 0 {
		return dto.NotFound("Empresa no encontrada")
	}
	return nil
}

func (s *tenantAccessService) build(db *gorm.DB, tenantID uuid.UUID) (dto.TenantAccess, *catalogIndex, *tenantAccess, error) {
	ix, err := s.loadCatalog(db)
	if err != nil {
		return dto.TenantAccess{}, nil, nil, err
	}
	access, err := s.loadTenantAccess(db, tenantID)
	if err != nil {
		return dto.TenantAccess{}, nil, nil, err
	}
	result := dto.TenantAccess{TenantID: tenantID, Clients: []dto.AccessItem{}, Modules: []dto.AccessItem{}, Interfaces: []dto.AccessInterface{}}
	for code, client := range ix.clients {
		result.Clients = append(result.Clients, dto.AccessItem{Code: code, Label: client.Label, Enabled: !access.clientsOff[code]})
	}
	for code, module := range ix.modules {
		result.Modules = append(result.Modules, dto.AccessItem{Code: code, Label: module.Label, Enabled: !access.modulesOff[code]})
	}
	for code, iface := range ix.interfaces {
		result.Interfaces = append(result.Interfaces, dto.AccessInterface{
			AccessItem: dto.AccessItem{Code: code, Label: iface.Label, Enabled: !access.interfacesOff[code]},
			Client:     iface.ClientCode, Module: iface.ModuleCode,
		})
	}
	sort.Slice(result.Clients, func(i, j int) bool { return result.Clients[i].Code < result.Clients[j].Code })
	sort.Slice(result.Modules, func(i, j int) bool {
		return ix.modules[result.Modules[i].Code].Sort < ix.modules[result.Modules[j].Code].Sort
	})
	sort.Slice(result.Interfaces, func(i, j int) bool {
		a, b := ix.interfaces[result.Interfaces[i].Code], ix.interfaces[result.Interfaces[j].Code]
		if a.ClientCode != b.ClientCode {
			return a.ClientCode < b.ClientCode
		}
		if a.ModuleCode != b.ModuleCode {
			return ix.modules[a.ModuleCode].Sort < ix.modules[b.ModuleCode].Sort
		}
		return a.Sort < b.Sort
	})
	return result, ix, access, nil
}

func (s *tenantAccessService) Get(ctx context.Context, tenantID uuid.UUID) (dto.TenantAccess, *dto.Error) {
	if apiErr := s.tenantExists(ctx, tenantID); apiErr != nil {
		return dto.TenantAccess{}, apiErr
	}
	access, _, _, err := s.build(s.platformDB(ctx), tenantID)
	if err != nil {
		return dto.TenantAccess{}, internal(err)
	}
	return access, nil
}

// enabledInterfaces lista las interfaces disponibles para un tenant, según el acceso dado.
func enabledInterfaces(ix *catalogIndex, access *tenantAccess) map[string]bool {
	enabled := map[string]bool{}
	for code := range ix.interfaces {
		if ok, _ := ix.interfaceState(access, code); ok {
			enabled[code] = true
		}
	}
	return enabled
}

func (s *tenantAccessService) impact(db *gorm.DB, tenantID uuid.UUID, ix *catalogIndex, before, after *tenantAccess) (dto.TenantAccessImpact, error) {
	was, now := enabledInterfaces(ix, before), enabledInterfaces(ix, after)
	disabled := []string{}
	for code := range was {
		if !now[code] {
			disabled = append(disabled, code)
		}
	}
	impact := dto.TenantAccessImpact{DisabledInterfaces: len(disabled)}
	if len(disabled) == 0 {
		return impact, nil
	}
	var roles int64
	err := db.Raw(`
		SELECT COUNT(DISTINCT r.id) FROM iam.roles r
		JOIN iam.role_permissions rp ON rp.role_id = r.id
		JOIN iam.permissions p ON p.code = rp.permission_code
		WHERE r.tenant_id = ? AND p.interface_code IN ?`, tenantID, disabled).Scan(&roles).Error
	impact.AffectedRoles = int(roles)
	return impact, err
}

// replaceRows deja en base solo lo que está apagado: una fila ausente significa habilitado.
func (s *tenantAccessService) replaceRows(tx *gorm.DB, tenantID uuid.UUID, clients, modules, interfaces map[string]bool) error {
	for _, model := range []any{&entities.IamTenantClient{}, &entities.IamTenantModule{}, &entities.IamTenantInterface{}} {
		if err := tx.Where("tenant_id = ?", tenantID).Delete(model).Error; err != nil {
			return err
		}
	}
	for code, enabled := range clients {
		if !enabled {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entities.IamTenantClient{TenantID: tenantID, ClientCode: code, Enabled: false}).Error; err != nil {
				return err
			}
		}
	}
	for code, enabled := range modules {
		if !enabled {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entities.IamTenantModule{TenantID: tenantID, ModuleCode: code, Enabled: false}).Error; err != nil {
				return err
			}
		}
	}
	for code, enabled := range interfaces {
		if !enabled {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entities.IamTenantInterface{TenantID: tenantID, InterfaceCode: code, Enabled: false}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *tenantAccessService) persist(ctx context.Context, actor dto.Actor, tenantID uuid.UUID, clients, modules, interfaces map[string]bool, summary string) (dto.TenantAccessResult, *dto.Error) {
	db := s.platformDB(ctx)
	_, ix, before, err := s.build(db, tenantID)
	if err != nil {
		return dto.TenantAccessResult{}, internal(err)
	}

	for code := range clients {
		if _, ok := ix.clients[code]; !ok {
			return dto.TenantAccessResult{}, dto.Invalid("Cliente desconocido: " + code)
		}
	}
	for code := range modules {
		if _, ok := ix.modules[code]; !ok {
			return dto.TenantAccessResult{}, dto.Invalid("Módulo desconocido: " + code)
		}
	}
	for code := range interfaces {
		if _, ok := ix.interfaces[code]; !ok {
			return dto.TenantAccessResult{}, dto.Invalid("Interfaz desconocida: " + code)
		}
	}

	var impact dto.TenantAccessImpact
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := s.replaceRows(tx, tenantID, clients, modules, interfaces); err != nil {
			return err
		}
		after, err := s.loadTenantAccess(tx, tenantID)
		if err != nil {
			return err
		}
		if impact, err = s.impact(tx, tenantID, ix, before, after); err != nil {
			return err
		}
		return recordAudit(tx, actor, &tenantID, entities.IamAuditEntityTenantModules, tenantID.String(), summary,
			map[string]any{"clients_off": sortedKeys(before.clientsOff), "modules_off": sortedKeys(before.modulesOff), "interfaces_off": sortedKeys(before.interfacesOff)},
			map[string]any{"clients_off": sortedKeys(offOnly(clients)), "modules_off": sortedKeys(offOnly(modules)), "interfaces_off": sortedKeys(offOnly(interfaces))})
	})
	if err != nil {
		return dto.TenantAccessResult{}, internal(err)
	}
	access, _, _, err := s.build(db, tenantID)
	if err != nil {
		return dto.TenantAccessResult{}, internal(err)
	}
	return dto.TenantAccessResult{Access: access, Impact: impact}, nil
}

func offOnly(values map[string]bool) map[string]bool {
	off := map[string]bool{}
	for code, enabled := range values {
		if !enabled {
			off[code] = true
		}
	}
	return off
}

// Update reemplaza el acceso completo del tenant: lo que no se envía queda habilitado.
func (s *tenantAccessService) Update(ctx context.Context, actor dto.Actor, tenantID uuid.UUID, req dto.TenantAccessUpdate) (dto.TenantAccessResult, *dto.Error) {
	if apiErr := s.tenantExists(ctx, tenantID); apiErr != nil {
		return dto.TenantAccessResult{}, apiErr
	}
	return s.persist(ctx, actor, tenantID, req.Clients, req.Modules, req.Interfaces, "Cambió el acceso de la empresa")
}

func (s *tenantAccessService) Copy(ctx context.Context, actor dto.Actor, tenantID uuid.UUID, req dto.TenantAccessCopyRequest) (dto.TenantAccessResult, *dto.Error) {
	if apiErr := s.tenantExists(ctx, tenantID); apiErr != nil {
		return dto.TenantAccessResult{}, apiErr
	}
	if apiErr := s.tenantExists(ctx, req.FromTenantID); apiErr != nil {
		return dto.TenantAccessResult{}, apiErr
	}
	source, err := s.loadTenantAccess(s.platformDB(ctx), req.FromTenantID)
	if err != nil {
		return dto.TenantAccessResult{}, internal(err)
	}
	asMap := func(off map[string]bool) map[string]bool {
		result := map[string]bool{}
		for code := range off {
			result[code] = false
		}
		return result
	}
	return s.persist(ctx, actor, tenantID, asMap(source.clientsOff), asMap(source.modulesOff), asMap(source.interfacesOff), "Copió el acceso de otra empresa")
}
