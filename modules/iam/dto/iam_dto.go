package dto

import (
	"net/http"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/google/uuid"
)

const (
	PermissionRolesManage = "web.iam.roles.manage"

	MaxBulkUsers      = 200
	DefaultAuditLimit = 25
	MaxAuditLimit     = 200
	VersionLayout     = time.RFC3339Nano

	MessageSuccess = "Operación realizada correctamente"
	MessageFailed  = "No se pudo completar la operación"
)

// Códigos de error estables: el SPA decide qué mostrar según el código, no según el texto.
const (
	CodeNotFound            = "not_found"
	CodeInvalidRequest      = "invalid_request"
	CodePrivilegeEscalation = "privilege_escalation"
	CodeSelfModification    = "self_modification"
	CodeLastAdmin           = "last_admin"
	CodeDefaultRoleRequired = "default_role_required"
	CodeRoleInUse           = "role_in_use"
	CodeModuleDisabled      = "module_disabled"
	CodeViewRequired        = "view_required"
	CodeProtectedRole       = "protected_role"
	CodeProtectedPermission = "protected_permission"
	CodeRoleCodeTaken       = "role_code_taken"
	CodeRoleModified        = "role_modified"
	CodeInvalidScope        = "invalid_scope"
	CodeUnknownPermission   = "unknown_permission"
	CodeInactiveRole        = "inactive_role"
	CodeLinkTaken           = "link_taken"
	CodeCodeTaken           = "code_taken"
)

type Error struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (e *Error) Error() string { return e.Message }

func NewError(status int, code, message string, details any) *Error {
	return &Error{Status: status, Code: code, Message: message, Details: details}
}

func NotFound(message string) *Error {
	return NewError(http.StatusNotFound, CodeNotFound, message, nil)
}

func Invalid(message string) *Error {
	return NewError(http.StatusBadRequest, CodeInvalidRequest, message, nil)
}

type Actor struct {
	UserID     uuid.UUID
	TenantID   uuid.UUID
	IsPlatform bool
}

type GrantInput struct {
	Permission string            `json:"permission" binding:"required"`
	Scope      entities.IamScope `json:"scope"`
}

type PermissionsRequest struct {
	ExpectedVersion string       `json:"expected_version"`
	Grants          []GrantInput `json:"grants"`
}

type ScopeChange struct {
	Permission string            `json:"permission"`
	From       entities.IamScope `json:"from"`
	To         entities.IamScope `json:"to"`
}

type PermissionsDiff struct {
	RoleID        uuid.UUID     `json:"role_id"`
	Added         []string      `json:"added"`
	Removed       []string      `json:"removed"`
	ChangedScope  []ScopeChange `json:"changed_scope"`
	AffectedUsers int           `json:"affected_users"`
	Version       string        `json:"version"`
}

type RoleFilter struct {
	Query  string
	Status string
}

type RoleSummary struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	IsDefault   bool      `json:"is_default"`
	IsTemplate  bool      `json:"is_template"`
	Status      bool      `json:"status"`
	Users       int       `json:"users"`
	Permissions int       `json:"permissions"`
	Copies      int       `json:"copies"`
	Version     string    `json:"version"`
}

type RoleGrant struct {
	Permission string            `json:"permission"`
	Scope      entities.IamScope `json:"scope"`
}

type RoleDetail struct {
	RoleSummary
	Grants []RoleGrant `json:"grants"`
}

type RoleCreateRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=100"`
	Description string `json:"description" binding:"max=500"`
}

type RoleCopyRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=100"`
	Description string `json:"description" binding:"max=500"`
}

type RoleCopyResponse struct {
	Role    RoleSummary `json:"role"`
	Skipped []string    `json:"skipped"`
}

type RoleUpdateRequest struct {
	Name        *string `json:"name" binding:"omitempty,min=2,max=100"`
	Description *string `json:"description" binding:"omitempty,max=500"`
	Status      *bool   `json:"status"`
}

type RoleUser struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
}

type UserRoleRequest struct {
	RoleID uuid.UUID `json:"role_id" binding:"required"`
}

type BulkUserRoleRequest struct {
	UserIDs []uuid.UUID `json:"user_ids" binding:"required,min=1"`
	RoleID  uuid.UUID   `json:"role_id" binding:"required"`
}

type UserRolePreview struct {
	UserID   uuid.UUID `json:"user_id"`
	FromRole string    `json:"from_role"`
	ToRole   string    `json:"to_role"`
	Added    []string  `json:"added"`
	Removed  []string  `json:"removed"`
}

type CatalogAction struct {
	Permission     string             `json:"permission"`
	Action         string             `json:"action"`
	Label          string             `json:"label"`
	Deprecated     bool               `json:"deprecated"`
	MaxScope       *entities.IamScope `json:"max_scope"`
	DisabledReason string             `json:"disabled_reason,omitempty"`
}

type CatalogInterface struct {
	Code           string          `json:"code"`
	Client         string          `json:"client"`
	Label          string          `json:"label"`
	Link           string          `json:"link"`
	Icon           *string         `json:"icon,omitempty"`
	Sort           int             `json:"sort"`
	Status         bool            `json:"status"`
	Enabled        bool            `json:"enabled"`
	DisabledReason string          `json:"disabled_reason,omitempty"`
	Actions        []CatalogAction `json:"actions"`
}

type CatalogModule struct {
	Code       string             `json:"code"`
	Label      string             `json:"label"`
	Link       *string            `json:"link,omitempty"`
	Icon       *string            `json:"icon,omitempty"`
	Kind       string             `json:"kind"`
	Sort       int                `json:"sort"`
	Status     bool               `json:"status"`
	Interfaces []CatalogInterface `json:"interfaces"`
}

type CatalogResponse struct {
	Clients    []ClientInfo    `json:"clients"`
	Modules    []CatalogModule `json:"modules"`
	IsPlatform bool            `json:"is_platform_actor"`
}

type ClientInfo struct {
	Code    string `json:"code"`
	Label   string `json:"label"`
	Status  bool   `json:"status"`
	Enabled bool   `json:"enabled"`
}

type CatalogModuleUpdate struct {
	Label  *string `json:"label" binding:"omitempty,min=1,max=100"`
	Link   *string `json:"link" binding:"omitempty,max=200"`
	Icon   *string `json:"icon" binding:"omitempty,max=50"`
	Status *bool   `json:"status"`
}

type CatalogInterfaceUpdate struct {
	Label  *string `json:"label" binding:"omitempty,min=1,max=100"`
	Link   *string `json:"link" binding:"omitempty,min=1,max=200"`
	Icon   *string `json:"icon" binding:"omitempty,max=50"`
	Status *bool   `json:"status"`
}

type CatalogModuleCreate struct {
	Code  string `json:"code" binding:"required,min=2,max=50"`
	Label string `json:"label" binding:"required,min=1,max=100"`
	Link  string `json:"link" binding:"max=200"`
	Icon  string `json:"icon" binding:"max=50"`
	Kind  string `json:"kind" binding:"omitempty,oneof=tenant platform"`
}

type CatalogActionInput struct {
	Action string `json:"action" binding:"required,min=2,max=40"`
	Label  string `json:"label" binding:"required,min=1,max=60"`
}

type CatalogInterfaceCreate struct {
	Client  string               `json:"client" binding:"required"`
	Module  string               `json:"module" binding:"required"`
	Slug    string               `json:"slug" binding:"required,min=2,max=50"`
	Label   string               `json:"label" binding:"required,min=1,max=100"`
	Link    string               `json:"link" binding:"required,min=1,max=200"`
	Icon    string               `json:"icon" binding:"max=50"`
	Actions []CatalogActionInput `json:"actions" binding:"required,min=1,dive"`
}

type CatalogOrderRequest struct {
	Modules    []string            `json:"modules"`
	Interfaces map[string][]string `json:"interfaces"`
}

type AccessItem struct {
	Code    string `json:"code"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
}

type AccessInterface struct {
	AccessItem
	Client string `json:"client"`
	Module string `json:"module"`
}

type TenantAccess struct {
	TenantID   uuid.UUID         `json:"tenant_id"`
	Clients    []AccessItem      `json:"clients"`
	Modules    []AccessItem      `json:"modules"`
	Interfaces []AccessInterface `json:"interfaces"`
}

type TenantAccessUpdate struct {
	Clients    map[string]bool `json:"clients"`
	Modules    map[string]bool `json:"modules"`
	Interfaces map[string]bool `json:"interfaces"`
}

type TenantAccessImpact struct {
	DisabledInterfaces int `json:"disabled_interfaces"`
	AffectedRoles      int `json:"affected_roles"`
}

type TenantAccessResult struct {
	Access TenantAccess       `json:"access"`
	Impact TenantAccessImpact `json:"impact"`
}

type TenantAccessCopyRequest struct {
	FromTenantID uuid.UUID `json:"from_tenant_id" binding:"required"`
}

type AuditFilter struct {
	TenantID *uuid.UUID
	Entity   string
	ActorID  *uuid.UUID
	From     *time.Time
	To       *time.Time
	Page     int
	Limit    int
}

type AuditEntry struct {
	ID               uuid.UUID               `json:"id"`
	TenantID         *uuid.UUID              `json:"tenant_id,omitempty"`
	ActorUserID      uuid.UUID               `json:"actor_user_id"`
	ActorName        string                  `json:"actor_name"`
	ActingAsPlatform bool                    `json:"acting_as_platform"`
	Entity           entities.IamAuditEntity `json:"entity"`
	EntityID         string                  `json:"entity_id"`
	Summary          string                  `json:"summary"`
	Change           entities.IamAuditChange `json:"change"`
	CreatedAt        time.Time               `json:"created_at"`
}

type AuditPage struct {
	Items []AuditEntry `json:"items"`
	Total int64        `json:"total"`
	Page  int          `json:"page"`
	Limit int          `json:"limit"`
}

type SimulatedPermission struct {
	Permission string            `json:"permission"`
	Label      string            `json:"label"`
	Granted    bool              `json:"granted"`
	Scope      entities.IamScope `json:"scope,omitempty"`
	Reason     string            `json:"reason,omitempty"`
}

type SimulationResult struct {
	Subject     string                `json:"subject"`
	Client      string                `json:"client"`
	AllAccess   bool                  `json:"all_access"`
	Permissions []SimulatedPermission `json:"permissions"`
}

type SyncResult struct {
	CreatedInterfaces  int `json:"created_interfaces"`
	CreatedPermissions int `json:"created_permissions"`
	Deprecated         int `json:"deprecated_permissions"`
	Reactivated        int `json:"reactivated_permissions"`
}
