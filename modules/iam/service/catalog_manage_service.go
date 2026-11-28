package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/dto"
	"gorm.io/gorm"
)

var (
	errActionTaken   = errors.New("acción repetida")
	errActionMissing = errors.New("acción inexistente")
	catalogSlug      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

func checkSlug(field, value string) *dto.Error {
	if !catalogSlug.MatchString(value) {
		return dto.Invalid(field + " solo admite minúsculas, números y guiones")
	}
	return nil
}

func optionalText(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func permissionLabel(actionLabel, interfaceLabel string) string {
	return fmt.Sprintf("%s · %s", strings.TrimSpace(actionLabel), interfaceLabel)
}

func nextSort(tx *gorm.DB, model any, where string, args ...any) (int, error) {
	var next int
	err := tx.Model(model).Where(where, args...).Select("COALESCE(MAX(sort), -1) + 1").Scan(&next).Error
	return next, err
}

func (s *catalogService) CreateModule(ctx context.Context, actor dto.Actor, req dto.CatalogModuleCreate) *dto.Error {
	code := strings.TrimSpace(req.Code)
	if apiErr := checkSlug("El código", code); apiErr != nil {
		return apiErr
	}
	kind := entities.IamModuleKind(req.Kind)
	if kind == "" {
		kind = entities.IamModuleKindTenant
	}
	db := s.platformDB(ctx)
	var count int64
	if err := db.Model(&entities.IamModule{}).Where("code = ?", code).Count(&count).Error; err != nil {
		return internal(err)
	}
	if count > 0 {
		return dto.NewError(http.StatusConflict, dto.CodeCodeTaken, "Ya existe un módulo con ese código", nil)
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		sort, err := nextSort(tx, &entities.IamModule{}, "1 = 1")
		if err != nil {
			return err
		}
		module := entities.IamModule{Code: code, Label: strings.TrimSpace(req.Label), Link: optionalText(req.Link), Icon: optionalText(req.Icon), Kind: kind, Sort: sort}
		if err := tx.Create(&module).Error; err != nil {
			return err
		}
		return recordAudit(tx, actor, nil, entities.IamAuditEntityCatalog, code, "Creó el módulo «"+module.Label+"»", nil, map[string]any{"code": code, "kind": kind})
	})
	if err != nil {
		return internal(err)
	}
	return nil
}

func (s *catalogService) CreateInterface(ctx context.Context, actor dto.Actor, req dto.CatalogInterfaceCreate) *dto.Error {
	slug := strings.TrimSpace(req.Slug)
	if apiErr := checkSlug("El identificador", slug); apiErr != nil {
		return apiErr
	}
	seen := map[string]bool{}
	for _, action := range req.Actions {
		if apiErr := checkSlug("La acción", action.Action); apiErr != nil {
			return apiErr
		}
		if seen[action.Action] {
			return dto.Invalid("Acción repetida: " + action.Action)
		}
		seen[action.Action] = true
	}
	link := strings.TrimSpace(req.Link)
	code := req.Client + "." + req.Module + "." + slug

	db := s.platformDB(ctx)
	var clients, modules, sameCode, sameLink int64
	if err := db.Model(&entities.IamClient{}).Where("code = ?", req.Client).Count(&clients).Error; err != nil {
		return internal(err)
	}
	if err := db.Model(&entities.IamModule{}).Where("code = ?", req.Module).Count(&modules).Error; err != nil {
		return internal(err)
	}
	if clients == 0 || modules == 0 {
		return dto.Invalid("Cliente o módulo desconocido")
	}
	if err := db.Model(&entities.IamInterface{}).Where("code = ?", code).Count(&sameCode).Error; err != nil {
		return internal(err)
	}
	if sameCode > 0 {
		return dto.NewError(http.StatusConflict, dto.CodeCodeTaken, "Ya existe una pantalla con ese identificador en el módulo", nil)
	}
	if err := db.Model(&entities.IamInterface{}).Where("client_code = ? AND link = ?", req.Client, link).Count(&sameLink).Error; err != nil {
		return internal(err)
	}
	if sameLink > 0 {
		return dto.NewError(http.StatusConflict, dto.CodeLinkTaken, "Otra pantalla de ese cliente ya usa ese enlace", nil)
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		sort, err := nextSort(tx, &entities.IamInterface{}, "module_code = ? AND client_code = ?", req.Module, req.Client)
		if err != nil {
			return err
		}
		label := strings.TrimSpace(req.Label)
		iface := entities.IamInterface{Code: code, ClientCode: req.Client, ModuleCode: req.Module, Label: label, Link: link, Icon: optionalText(req.Icon), Sort: sort}
		if err := tx.Create(&iface).Error; err != nil {
			return err
		}
		for _, action := range req.Actions {
			permission := entities.IamPermission{Code: code + "." + action.Action, InterfaceCode: code, Action: action.Action, Label: permissionLabel(action.Label, label)}
			if err := tx.Create(&permission).Error; err != nil {
				return err
			}
		}
		return recordAudit(tx, actor, nil, entities.IamAuditEntityCatalog, code, "Creó la pantalla «"+label+"»", nil, map[string]any{"code": code, "actions": len(req.Actions)})
	})
	if err != nil {
		return internal(err)
	}
	return nil
}

func (s *catalogService) findInterface(db *gorm.DB, code string) (entities.IamInterface, *dto.Error) {
	var iface entities.IamInterface
	found := db.Where("code = ?", code).Limit(1).Find(&iface)
	if found.Error != nil {
		return iface, internal(found.Error)
	}
	if found.RowsAffected == 0 {
		return iface, dto.NotFound("Pantalla no encontrada")
	}
	return iface, nil
}

func (s *catalogService) AddAction(ctx context.Context, actor dto.Actor, interfaceCode string, req dto.CatalogActionInput) *dto.Error {
	if apiErr := checkSlug("La acción", req.Action); apiErr != nil {
		return apiErr
	}
	db := s.platformDB(ctx)
	iface, apiErr := s.findInterface(db, interfaceCode)
	if apiErr != nil {
		return apiErr
	}
	code := interfaceCode + "." + req.Action
	label := permissionLabel(req.Label, iface.Label)
	err := db.Transaction(func(tx *gorm.DB) error {
		var existing entities.IamPermission
		found := tx.Where("code = ?", code).Limit(1).Find(&existing)
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected > 0 {
			if existing.DeprecatedAt == nil {
				return errActionTaken
			}
			if err := tx.Model(&entities.IamPermission{}).Where("code = ?", code).Updates(map[string]any{"deprecated_at": nil, "label": label}).Error; err != nil {
				return err
			}
		} else if err := tx.Create(&entities.IamPermission{Code: code, InterfaceCode: interfaceCode, Action: req.Action, Label: label}).Error; err != nil {
			return err
		}
		return recordAudit(tx, actor, nil, entities.IamAuditEntityCatalog, code, "Agregó la acción «"+req.Label+"» a «"+iface.Label+"»", nil, map[string]any{"permission": code})
	})
	if errors.Is(err, errActionTaken) {
		return dto.NewError(http.StatusConflict, dto.CodeCodeTaken, "La pantalla ya tiene esa acción", nil)
	}
	if err != nil {
		return internal(err)
	}
	return nil
}

func (s *catalogService) RemoveAction(ctx context.Context, actor dto.Actor, interfaceCode, action string) *dto.Error {
	db := s.platformDB(ctx)
	iface, apiErr := s.findInterface(db, interfaceCode)
	if apiErr != nil {
		return apiErr
	}
	code := interfaceCode + "." + action
	err := db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&entities.IamPermission{}).Where("code = ? AND deprecated_at IS NULL", code).Update("deprecated_at", time.Now())
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errActionMissing
		}
		return recordAudit(tx, actor, nil, entities.IamAuditEntityCatalog, code, "Quitó la acción «"+action+"» de «"+iface.Label+"»", map[string]any{"permission": code}, nil)
	})
	if errors.Is(err, errActionMissing) {
		return dto.NotFound("Acción no encontrada")
	}
	if err != nil {
		return internal(err)
	}
	return nil
}
