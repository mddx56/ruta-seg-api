package query

import (
	"strings"
	"time"

	"github.com/Caknoooo/go-pagination"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	"gorm.io/gorm"
)

type User struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	TelpNumber string `json:"telp_number"`
	Role       string `json:"role"`
	ImageUrl   string `json:"image_url"`
	IsVerified bool   `json:"is_verified"`
	IsBlocked  bool   `json:"is_blocked"`
	Status     bool   `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type UserFilter struct {
	pagination.BaseFilter
	Role     string `form:"role"`
	Blocked  string `form:"blocked"`
	Disabled string `form:"disabled"`
	Verified string `form:"verified"`
}

var listableRoles = []string{constants.ENUM_ROLE_USER, constants.ENUM_ROLE_INSTALLER}

func (f *UserFilter) ApplyFilters(query *gorm.DB) *gorm.DB {
	roles := listableRoles
	if f.Role == constants.ENUM_ROLE_USER || f.Role == constants.ENUM_ROLE_INSTALLER {
		roles = []string{f.Role}
	}
	query = query.Where("role IN ?", roles)

	if value, ok := parseBool(f.Blocked); ok {
		query = query.Where("is_blocked = ?", value)
	}
	if value, ok := parseBool(f.Verified); ok {
		query = query.Where("is_verified = ?", value)
	}
	if value, ok := parseBool(f.Disabled); ok {
		query = query.Where("status = ?", !value)
	}

	if term := strings.TrimSpace(f.Pagination.Search); term != "" {
		like := utils.LikePattern(term)
		query = query.Where("(name ILIKE ? OR email ILIKE ? OR username ILIKE ? OR telp_number ILIKE ?)", like, like, like, like)
	}
	return query
}

func parseBool(value string) (bool, bool) {
	switch value {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

func (f *UserFilter) GetTableName() string {
	return "users"
}

// GetSearchFields queda vacío a propósito: la búsqueda se arma completa en ApplyFilters para que el total coincida.
func (f *UserFilter) GetSearchFields() []string {
	return nil
}

func (f *UserFilter) GetDefaultSort() string {
	return "created_at desc"
}

func (f *UserFilter) GetIncludes() []string {
	return f.Includes
}

func (f *UserFilter) GetPagination() pagination.PaginationRequest {
	return f.Pagination
}

func (f *UserFilter) Validate() {
	var validIncludes []string
	allowedIncludes := f.GetAllowedIncludes()
	for _, include := range f.Includes {
		if allowedIncludes[include] {
			validIncludes = append(validIncludes, include)
		}
	}
	f.Includes = validIncludes
}

func (f *UserFilter) GetAllowedIncludes() map[string]bool {
	return map[string]bool{}
}
