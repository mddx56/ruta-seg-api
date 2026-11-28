package service

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/catalog"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/samber/do"
	"gorm.io/gorm"
)

type CatalogService interface {
	Tree(ctx context.Context, actor dto.Actor, client string, platformView bool) (dto.CatalogResponse, *dto.Error)
	UpdateModule(ctx context.Context, actor dto.Actor, code string, req dto.CatalogModuleUpdate) *dto.Error
	UpdateInterface(ctx context.Context, actor dto.Actor, code string, req dto.CatalogInterfaceUpdate) *dto.Error
	Reorder(ctx context.Context, actor dto.Actor, req dto.CatalogOrderRequest) *dto.Error
	Sync(ctx context.Context, actor dto.Actor) (dto.SyncResult, *dto.Error)
	CreateModule(ctx context.Context, actor dto.Actor, req dto.CatalogModuleCreate) *dto.Error
	CreateInterface(ctx context.Context, actor dto.Actor, req dto.CatalogInterfaceCreate) *dto.Error
	AddAction(ctx context.Context, actor dto.Actor, interfaceCode string, req dto.CatalogActionInput) *dto.Error
	RemoveAction(ctx context.Context, actor dto.Actor, interfaceCode, action string) *dto.Error
}

type catalogService struct {
	base
}

func NewCatalogService(injector *do.Injector) (CatalogService, error) {
	return &catalogService{base{db: do.MustInvokeNamed[*gorm.DB](injector, constants.DB)}}, nil
}

// Tree arma el catálogo para el editor de permisos (platformView=false) o para administrarlo (platformView=true, solo plataforma).
// En el editor cada acción trae hasta qué alcance puede conceder el actor y por qué no puede, si no puede.
func (s *catalogService) Tree(ctx context.Context, actor dto.Actor, client string, platformView bool) (dto.CatalogResponse, *dto.Error) {
	if platformView && !actor.IsPlatform {
		return dto.CatalogResponse{}, dto.NewError(http.StatusForbidden, dto.CodeProtectedRole, "Solo la plataforma ve el catálogo completo", nil)
	}
	db := s.platformDB(ctx)
	ix, err := s.loadCatalog(db)
	if err != nil {
		return dto.CatalogResponse{}, internal(err)
	}
	var access *tenantAccess
	if !platformView {
		if access, err = s.loadTenantAccess(db, actor.TenantID); err != nil {
			return dto.CatalogResponse{}, internal(err)
		}
	}
	all, actorGrants, _, err := s.actorGrants(ctx, actor)
	if err != nil {
		return dto.CatalogResponse{}, internal(err)
	}

	response := dto.CatalogResponse{Clients: []dto.ClientInfo{}, Modules: []dto.CatalogModule{}, IsPlatform: actor.IsPlatform}
	for code, row := range ix.clients {
		enabled := true
		if access != nil {
			enabled = !access.clientsOff[code]
		}
		response.Clients = append(response.Clients, dto.ClientInfo{Code: code, Label: row.Label, Status: row.Status, Enabled: enabled})
	}
	sort.Slice(response.Clients, func(i, j int) bool { return response.Clients[i].Code < response.Clients[j].Code })

	modules := make([]entities.IamModule, 0, len(ix.modules))
	for _, module := range ix.modules {
		if !platformView && module.Kind == entities.IamModuleKindPlatform {
			continue
		}
		modules = append(modules, module)
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].Sort < modules[j].Sort })

	for _, module := range modules {
		item := dto.CatalogModule{Code: module.Code, Label: module.Label, Link: module.Link, Icon: module.Icon, Kind: string(module.Kind), Sort: module.Sort, Status: module.Status, Interfaces: []dto.CatalogInterface{}}

		interfaces := []entities.IamInterface{}
		for _, iface := range ix.interfaces {
			if iface.ModuleCode == module.Code && (client == "" || iface.ClientCode == client) {
				interfaces = append(interfaces, iface)
			}
		}
		sort.Slice(interfaces, func(i, j int) bool {
			if interfaces[i].ClientCode != interfaces[j].ClientCode {
				return interfaces[i].ClientCode < interfaces[j].ClientCode
			}
			return interfaces[i].Sort < interfaces[j].Sort
		})

		for _, iface := range interfaces {
			enabled, reason := ix.interfaceState(access, iface.Code)
			if platformView {
				enabled, reason = iface.Status, ""
			}
			entry := dto.CatalogInterface{Code: iface.Code, Client: iface.ClientCode, Label: iface.Label, Link: iface.Link, Icon: iface.Icon, Sort: iface.Sort, Status: iface.Status, Enabled: enabled, DisabledReason: reason, Actions: []dto.CatalogAction{}}
			for _, permission := range ix.byInterface[iface.Code] {
				action := dto.CatalogAction{Permission: permission.Code, Action: permission.Action, Label: permission.Label, Deprecated: permission.DeprecatedAt != nil}
				if !platformView {
					max := maxScopeFor(all, actorGrants, permission.Code)
					action.MaxScope = max
					switch {
					case !enabled:
						action.DisabledReason = reason
					case max == nil:
						action.DisabledReason = ReasonNoPermission
					}
				}
				entry.Actions = append(entry.Actions, action)
			}
			item.Interfaces = append(item.Interfaces, entry)
		}
		response.Modules = append(response.Modules, item)
	}
	return response, nil
}

func maxScopeFor(all bool, actor grantMap, permission string) *entities.IamScope {
	if all {
		scope := entities.IamScopeTenant
		return &scope
	}
	if scope, ok := actor[permission]; ok {
		return &scope
	}
	return nil
}

func (s *catalogService) UpdateModule(ctx context.Context, actor dto.Actor, code string, req dto.CatalogModuleUpdate) *dto.Error {
	db := s.platformDB(ctx)
	var module entities.IamModule
	found := db.Where("code = ?", code).Limit(1).Find(&module)
	if found.Error != nil {
		return internal(found.Error)
	}
	if found.RowsAffected == 0 {
		return dto.NotFound("Módulo no encontrado")
	}
	updates := map[string]any{}
	if req.Label != nil {
		updates["label"] = strings.TrimSpace(*req.Label)
	}
	if req.Link != nil {
		link := strings.TrimSpace(*req.Link)
		if link == "" {
			updates["link"] = nil
		} else {
			updates["link"] = link
		}
	}
	if req.Icon != nil {
		icon := strings.TrimSpace(*req.Icon)
		if icon == "" {
			updates["icon"] = nil
		} else {
			updates["icon"] = icon
		}
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if len(updates) == 0 {
		return nil
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&entities.IamModule{}).Where("code = ?", code).Updates(updates).Error; err != nil {
			return err
		}
		return recordAudit(tx, actor, nil, entities.IamAuditEntityCatalog, code, "Editó el módulo «"+module.Label+"» del catálogo",
			map[string]any{"label": module.Label, "status": module.Status}, updates)
	})
	if err != nil {
		return internal(err)
	}
	return nil
}

func (s *catalogService) UpdateInterface(ctx context.Context, actor dto.Actor, code string, req dto.CatalogInterfaceUpdate) *dto.Error {
	db := s.platformDB(ctx)
	var iface entities.IamInterface
	found := db.Where("code = ?", code).Limit(1).Find(&iface)
	if found.Error != nil {
		return internal(found.Error)
	}
	if found.RowsAffected == 0 {
		return dto.NotFound("Interfaz no encontrada")
	}
	updates := map[string]any{}
	if req.Label != nil {
		updates["label"] = strings.TrimSpace(*req.Label)
	}
	if req.Link != nil {
		link := strings.TrimSpace(*req.Link)
		var taken int64
		if err := db.Model(&entities.IamInterface{}).Where("client_code = ? AND link = ? AND code <> ?", iface.ClientCode, link, code).Count(&taken).Error; err != nil {
			return internal(err)
		}
		if taken > 0 {
			return dto.NewError(http.StatusConflict, dto.CodeLinkTaken, "Ya existe otra interfaz con ese link en el mismo cliente", nil)
		}
		updates["link"] = link
	}
	if req.Icon != nil {
		icon := strings.TrimSpace(*req.Icon)
		if icon == "" {
			updates["icon"] = nil
		} else {
			updates["icon"] = icon
		}
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if len(updates) == 0 {
		return nil
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&entities.IamInterface{}).Where("code = ?", code).Updates(updates).Error; err != nil {
			return err
		}
		return recordAudit(tx, actor, nil, entities.IamAuditEntityCatalog, code, "Editó la interfaz «"+iface.Label+"» del catálogo",
			map[string]any{"label": iface.Label, "link": iface.Link, "status": iface.Status}, updates)
	})
	if err != nil {
		return internal(err)
	}
	return nil
}

func (s *catalogService) Reorder(ctx context.Context, actor dto.Actor, req dto.CatalogOrderRequest) *dto.Error {
	err := s.platformDB(ctx).Transaction(func(tx *gorm.DB) error {
		for position, code := range req.Modules {
			if err := tx.Model(&entities.IamModule{}).Where("code = ?", code).Update("sort", position).Error; err != nil {
				return err
			}
		}
		for _, codes := range req.Interfaces {
			for position, code := range codes {
				if err := tx.Model(&entities.IamInterface{}).Where("code = ?", code).Update("sort", position).Error; err != nil {
					return err
				}
			}
		}
		return recordAudit(tx, actor, nil, entities.IamAuditEntityCatalog, "order", "Reordenó el catálogo", nil, map[string]any{"modules": len(req.Modules)})
	})
	if err != nil {
		return internal(err)
	}
	return nil
}

func (s *catalogService) Sync(ctx context.Context, actor dto.Actor) (dto.SyncResult, *dto.Error) {
	result, err := catalog.Sync(s.platformDB(ctx))
	if err != nil {
		return dto.SyncResult{}, internal(err)
	}
	summary := dto.SyncResult{CreatedInterfaces: result.CreatedInterfaces, CreatedPermissions: result.CreatedPermissions, Deprecated: result.Deprecated, Reactivated: result.Reactivated}
	err = s.platformDB(ctx).Transaction(func(tx *gorm.DB) error {
		return recordAudit(tx, actor, nil, entities.IamAuditEntityCatalog, "sync", "Sincronizó el catálogo", nil, map[string]any{"result": summary})
	})
	if err != nil {
		return summary, internal(err)
	}
	return summary, nil
}
