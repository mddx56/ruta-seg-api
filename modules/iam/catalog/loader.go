// Package catalog carga el catálogo de IAM (clientes, módulos, interfaces, acciones y roles semilla)
// desde catalog.json, un dato embebido en el binario: editar el JSON no requiere tocar código.
package catalog

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"gorm.io/gorm"
)

//go:embed catalog.json
var rawCatalog []byte

const (
	createWhenAlways         = "always"
	createWhenHasLegacyUsers = "has_legacy_users"

	patternSuffix           = ".*"
	platformRoleCode        = "super_admin"
	platformRoleName        = "Super administrador"
	platformRoleDescription = "Acceso total a la plataforma"
	platformLegacyRole      = "super_admin"
	permissionLabelFormat   = "%s · %s"
)

type File struct {
	Clients      []ClientEntry     `json:"clients"`
	ActionLabels map[string]string `json:"action_labels"`
	Modules      []ModuleEntry     `json:"modules"`
	Interfaces   []InterfaceEntry  `json:"interfaces"`
	SeedRoles    []SeedRole        `json:"seed_roles"`
}

type ClientEntry struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type ModuleEntry struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Icon  string `json:"icon"`
	Kind  string `json:"kind"`
	Sort  int    `json:"sort"`
}

type InterfaceEntry struct {
	Code    string   `json:"code"`
	Client  string   `json:"client"`
	Module  string   `json:"module"`
	Label   string   `json:"label"`
	Link    string   `json:"link"`
	Icon    string   `json:"icon"`
	Sort    int      `json:"sort"`
	Status  *bool    `json:"status"`
	Actions []string `json:"actions"`
}

type SeedRole struct {
	Code        string      `json:"code"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	LegacyRole  string      `json:"legacy_role"`
	CreateWhen  string      `json:"create_when"`
	Default     bool        `json:"default"`
	Grants      []SeedGrant `json:"grants"`
}

type SeedGrant struct {
	Match []string `json:"match"`
	Scope string   `json:"scope"`
}

type SyncResult struct {
	CreatedInterfaces  int `json:"created_interfaces"`
	CreatedPermissions int `json:"created_permissions"`
	Deprecated         int `json:"deprecated_permissions"`
	Reactivated        int `json:"reactivated_permissions"`
}

type SeedResult struct {
	CreatedRoles     int `json:"created_roles"`
	AssignedUsers    int `json:"assigned_users"`
	UsersWithoutRole int `json:"users_without_role"`
}

func Parse() (File, error) {
	var file File
	if err := json.Unmarshal(rawCatalog, &file); err != nil {
		return File{}, fmt.Errorf("catálogo de IAM inválido: %w", err)
	}
	return file, nil
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func permissionCode(interfaceCode, action string) string {
	return interfaceCode + "." + action
}

// Sync agrega lo que falta del catálogo y nunca pisa lo editado desde la UI (etiquetas, links, íconos, orden, estado).
// Es solo alta: no depreca, no reactiva ni cambia etiquetas, porque la base es la fuente de verdad y la UI también crea y quita.
func Sync(db *gorm.DB) (SyncResult, error) {
	file, err := Parse()
	if err != nil {
		return SyncResult{}, err
	}
	var result SyncResult

	err = db.Transaction(func(tx *gorm.DB) error {
		for _, entry := range file.Clients {
			row := entities.IamClient{Code: entry.Code, Label: entry.Label}
			if err := tx.Where("code = ?", entry.Code).FirstOrCreate(&row).Error; err != nil {
				return err
			}
		}

		for _, entry := range file.Modules {
			row := entities.IamModule{Code: entry.Code, Label: entry.Label, Icon: optional(entry.Icon), Kind: entities.IamModuleKind(entry.Kind), Sort: entry.Sort}
			if err := tx.Where("code = ?", entry.Code).FirstOrCreate(&row).Error; err != nil {
				return err
			}
		}

		for _, entry := range file.Interfaces {
			var existing int64
			if err := tx.Model(&entities.IamInterface{}).Where("code = ?", entry.Code).Count(&existing).Error; err != nil {
				return err
			}
			if existing == 0 {
				row := entities.IamInterface{Code: entry.Code, ClientCode: entry.Client, ModuleCode: entry.Module, Label: entry.Label, Link: entry.Link, Icon: optional(entry.Icon), Sort: entry.Sort}
				if err := tx.Create(&row).Error; err != nil {
					return err
				}
				if entry.Status != nil && !*entry.Status {
					if err := tx.Model(&entities.IamInterface{}).Where("code = ?", entry.Code).Update("status", false).Error; err != nil {
						return err
					}
				}
				result.CreatedInterfaces++
			}

			for _, action := range entry.Actions {
				code := permissionCode(entry.Code, action)
				label := fmt.Sprintf(permissionLabelFormat, file.ActionLabels[action], entry.Label)

				var permission entities.IamPermission
				found := tx.Where("code = ?", code).Limit(1).Find(&permission)
				if found.Error != nil {
					return found.Error
				}
				if found.RowsAffected == 0 {
					permission = entities.IamPermission{Code: code, InterfaceCode: entry.Code, Action: action, Label: label}
					if err := tx.Create(&permission).Error; err != nil {
						return err
					}
					result.CreatedPermissions++
					continue
				}
			}
		}

		return nil
	})
	return result, err
}

func matches(patterns []string, code string) bool {
	for _, pattern := range patterns {
		if strings.HasSuffix(pattern, patternSuffix) {
			if strings.HasPrefix(code, strings.TrimSuffix(pattern, "*")) {
				return true
			}
			continue
		}
		if pattern == code {
			return true
		}
	}
	return false
}

// SeedRoles crea el rol de plataforma y los roles semilla de cada tenant y asigna users.role_id a quienes aún no lo tienen.
// Un rol que ya existe no se toca: lo editado desde la UI nunca se pisa.
func SeedRoles(ctx context.Context, db *gorm.DB) (SeedResult, error) {
	file, err := Parse()
	if err != nil {
		return SeedResult{}, err
	}
	platformDB := db.WithContext(tenant.WithPlatformScope(ctx))
	var result SeedResult

	var grantableCodes []string
	if err := platformDB.Raw(`
		SELECT p.code
		FROM iam.permissions p
		JOIN iam.interfaces i ON i.code = p.interface_code
		JOIN iam.modules m ON m.code = i.module_code
		WHERE p.deprecated_at IS NULL AND i.status = true AND m.kind <> ?`, entities.IamModuleKindPlatform).Scan(&grantableCodes).Error; err != nil {
		return result, err
	}

	err = platformDB.Transaction(func(tx *gorm.DB) error {
		var platformRole entities.IamRole
		found := tx.Where("tenant_id IS NULL AND code = ? AND is_platform = true", platformRoleCode).Limit(1).Find(&platformRole)
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected == 0 {
			description := platformRoleDescription
			platformRole = entities.IamRole{Code: platformRoleCode, Name: platformRoleName, Description: &description, IsPlatform: true}
			if err := tx.Create(&platformRole).Error; err != nil {
				return err
			}
			result.CreatedRoles++
		}
		assigned := tx.Model(&entities.User{}).Where("role_id IS NULL AND role = ?", platformLegacyRole).Update("role_id", platformRole.ID)
		if assigned.Error != nil {
			return assigned.Error
		}
		result.AssignedUsers += int(assigned.RowsAffected)

		var tenants []entities.Tenant
		if err := tx.Find(&tenants).Error; err != nil {
			return err
		}
		for _, tenantRow := range tenants {
			for _, seed := range file.SeedRoles {
				tenantID := tenantRow.ID

				var role entities.IamRole
				found := tx.Where("tenant_id = ? AND code = ?", tenantID, seed.Code).Limit(1).Find(&role)
				if found.Error != nil {
					return found.Error
				}
				if found.RowsAffected == 0 {
					if seed.CreateWhen == createWhenHasLegacyUsers {
						var legacyUsers int64
						if err := tx.Model(&entities.User{}).Where("tenant_id = ? AND role = ?", tenantID, seed.LegacyRole).Count(&legacyUsers).Error; err != nil {
							return err
						}
						if legacyUsers == 0 {
							continue
						}
					}
					description := seed.Description
					role = entities.IamRole{TenantID: &tenantID, Code: seed.Code, Name: seed.Name, Description: &description, IsDefault: seed.Default}
					if err := tx.Create(&role).Error; err != nil {
						return err
					}
					result.CreatedRoles++

					granted := make(map[string]entities.IamScope)
					for _, grant := range seed.Grants {
						for _, candidate := range grantableCodes {
							if matches(grant.Match, candidate) {
								granted[candidate] = entities.IamScope(grant.Scope)
							}
						}
					}
					for code, scope := range granted {
						if err := tx.Create(&entities.IamRolePermission{RoleID: role.ID, PermissionCode: code, Scope: scope}).Error; err != nil {
							return err
						}
					}
				}

				if seed.LegacyRole != "" {
					assigned := tx.Model(&entities.User{}).
						Where("tenant_id = ? AND role_id IS NULL AND role = ?", tenantID, seed.LegacyRole).
						Update("role_id", role.ID)
					if assigned.Error != nil {
						return assigned.Error
					}
					result.AssignedUsers += int(assigned.RowsAffected)
				}
			}
		}

		var withoutRole int64
		if err := tx.Model(&entities.User{}).Where("role_id IS NULL").Count(&withoutRole).Error; err != nil {
			return err
		}
		result.UsersWithoutRole = int(withoutRole)
		return nil
	})
	return result, err
}
