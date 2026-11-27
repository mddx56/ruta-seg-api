package service

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database"
	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/tenant/dto"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

// cacheTTL acota cuánto tarda en verse un cambio hecho desde otra instancia;
// los cambios hechos en esta instancia invalidan la caché al instante.
const cacheTTL = 60 * time.Second

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type TenantService interface {
	// Resolve elige el tenant de un request sin token: header X-Tenant, luego el
	// dominio de Origin o Host, y por último el tenant por defecto. explicit es
	// false solo en este último caso.
	Resolve(ctx context.Context, slugHeader, origin, host string) (entities.Tenant, bool, error)
	Default(ctx context.Context) (entities.Tenant, error)
	BySlug(ctx context.Context, slug string) (entities.Tenant, error)
	ByID(ctx context.Context, id uuid.UUID) (entities.Tenant, error)
	// Current devuelve el tenant del contexto del request.
	Current(ctx context.Context) (entities.Tenant, error)
	Settings(ctx context.Context) (entities.TenantSettings, error)
	// Active devuelve los tenants habilitados, con secretos incluidos: solo para uso interno (gRPC).
	Active(ctx context.Context) ([]entities.Tenant, error)

	List(ctx context.Context) ([]dto.TenantResponse, error)
	Create(ctx context.Context, req dto.TenantCreateRequest) (dto.TenantResponse, error)
	Update(ctx context.Context, id uuid.UUID, req dto.TenantUpdateRequest) (dto.TenantResponse, error)
	ChangeStatus(ctx context.Context, id uuid.UUID) (dto.TenantResponse, error)
}

type tenantService struct {
	db *gorm.DB

	mu       sync.RWMutex
	tenants  []entities.Tenant
	loadedAt time.Time
}

func NewTenantService(injector *do.Injector) (TenantService, error) {
	db := do.MustInvokeNamed[*gorm.DB](injector, constants.DB)
	return &tenantService{db: db}, nil
}

func (s *tenantService) all(ctx context.Context) ([]entities.Tenant, error) {
	s.mu.RLock()
	if s.tenants != nil && time.Since(s.loadedAt) < cacheTTL {
		cached := s.tenants
		s.mu.RUnlock()
		return cached, nil
	}
	s.mu.RUnlock()

	var rows []entities.Tenant
	if err := s.db.WithContext(ctx).Order("created_at").Find(&rows).Error; err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.tenants = rows
	s.loadedAt = time.Now()
	s.mu.Unlock()
	return rows, nil
}

func (s *tenantService) invalidate() {
	s.mu.Lock()
	s.tenants = nil
	s.mu.Unlock()
}

func (s *tenantService) find(ctx context.Context, match func(entities.Tenant) bool) (entities.Tenant, error) {
	rows, err := s.all(ctx)
	if err != nil {
		return entities.Tenant{}, err
	}
	for _, row := range rows {
		if match(row) {
			return row, nil
		}
	}
	return entities.Tenant{}, dto.ErrTenantNotFound
}

func (s *tenantService) BySlug(ctx context.Context, slug string) (entities.Tenant, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	return s.find(ctx, func(t entities.Tenant) bool { return t.Slug == slug })
}

func (s *tenantService) ByID(ctx context.Context, id uuid.UUID) (entities.Tenant, error) {
	return s.find(ctx, func(t entities.Tenant) bool { return t.ID == id })
}

func (s *tenantService) Default(ctx context.Context) (entities.Tenant, error) {
	return s.BySlug(ctx, database.DefaultTenantSlug())
}

func (s *tenantService) Resolve(ctx context.Context, slugHeader, origin, host string) (entities.Tenant, bool, error) {
	if slugHeader = strings.TrimSpace(slugHeader); slugHeader != "" {
		found, err := s.BySlug(ctx, slugHeader)
		return found, true, err
	}

	for _, candidate := range []string{hostname(origin), hostname(host)} {
		if candidate == "" {
			continue
		}
		found, err := s.find(ctx, func(t entities.Tenant) bool {
			for _, domain := range t.Domains {
				if strings.EqualFold(domain, candidate) {
					return true
				}
			}
			return false
		})
		if err == nil {
			return found, true, nil
		}
		if !errors.Is(err, dto.ErrTenantNotFound) {
			return entities.Tenant{}, false, err
		}
	}

	found, err := s.Default(ctx)
	return found, false, err
}

func (s *tenantService) Current(ctx context.Context) (entities.Tenant, error) {
	id, ok := tenant.FromContext(ctx)
	if !ok {
		return entities.Tenant{}, tenant.ErrMissingTenant
	}
	return s.ByID(ctx, id)
}

func (s *tenantService) Settings(ctx context.Context) (entities.TenantSettings, error) {
	current, err := s.Current(ctx)
	if err != nil {
		return entities.TenantSettings{}, err
	}
	return current.Settings, nil
}

func (s *tenantService) Active(ctx context.Context) ([]entities.Tenant, error) {
	rows, err := s.all(ctx)
	if err != nil {
		return nil, err
	}
	active := make([]entities.Tenant, 0, len(rows))
	for _, row := range rows {
		if row.Status {
			active = append(active, row)
		}
	}
	return active, nil
}

func (s *tenantService) List(ctx context.Context) ([]dto.TenantResponse, error) {
	var rows []entities.Tenant
	if err := s.db.WithContext(ctx).Order("created_at").Find(&rows).Error; err != nil {
		return nil, err
	}
	responses := make([]dto.TenantResponse, 0, len(rows))
	for _, row := range rows {
		responses = append(responses, dto.ToResponse(row))
	}
	return responses, nil
}

func (s *tenantService) Create(ctx context.Context, req dto.TenantCreateRequest) (dto.TenantResponse, error) {
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if len(slug) < 2 || len(slug) > 50 || !slugPattern.MatchString(slug) {
		return dto.TenantResponse{}, dto.ErrInvalidSlug
	}

	var count int64
	if err := s.db.WithContext(ctx).Model(&entities.Tenant{}).Where("slug = ?", slug).Count(&count).Error; err != nil {
		return dto.TenantResponse{}, err
	}
	if count > 0 {
		return dto.TenantResponse{}, dto.ErrDuplicateSlug
	}

	domains := normalizeDomains(req.Domains)
	if err := s.ensureDomainsFree(ctx, uuid.Nil, domains); err != nil {
		return dto.TenantResponse{}, err
	}

	created := entities.Tenant{
		Slug:                slug,
		Name:                strings.TrimSpace(req.Name),
		Domains:             domains,
		NotificationsAPIKey: req.NotificationsAPIKey,
		Settings:            req.Settings,
	}
	created.Status = true
	if err := s.db.WithContext(ctx).Create(&created).Error; err != nil {
		return dto.TenantResponse{}, err
	}
	s.invalidate()
	return dto.ToResponse(created), nil
}

func (s *tenantService) Update(ctx context.Context, id uuid.UUID, req dto.TenantUpdateRequest) (dto.TenantResponse, error) {
	var existing entities.Tenant
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.TenantResponse{}, dto.ErrTenantNotFound
		}
		return dto.TenantResponse{}, err
	}

	if req.Name != nil {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.Domains != nil {
		domains := normalizeDomains(req.Domains)
		if err := s.ensureDomainsFree(ctx, id, domains); err != nil {
			return dto.TenantResponse{}, err
		}
		existing.Domains = domains
	}
	if req.NotificationsAPIKey != nil {
		existing.NotificationsAPIKey = req.NotificationsAPIKey
	}
	if req.Settings != nil {
		existing.Settings = *req.Settings
	}

	if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
		return dto.TenantResponse{}, err
	}
	s.invalidate()
	return dto.ToResponse(existing), nil
}

func (s *tenantService) ChangeStatus(ctx context.Context, id uuid.UUID) (dto.TenantResponse, error) {
	var existing entities.Tenant
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.TenantResponse{}, dto.ErrTenantNotFound
		}
		return dto.TenantResponse{}, err
	}
	if existing.Slug == database.DefaultTenantSlug() && existing.Status {
		return dto.TenantResponse{}, errors.New("no se puede deshabilitar el tenant por defecto")
	}

	existing.Status = !existing.Status
	if err := s.db.WithContext(ctx).Model(&existing).Update("status", existing.Status).Error; err != nil {
		return dto.TenantResponse{}, err
	}
	s.invalidate()
	return dto.ToResponse(existing), nil
}

func (s *tenantService) ensureDomainsFree(ctx context.Context, ownerID uuid.UUID, domains []string) error {
	rows, err := s.all(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.ID == ownerID {
			continue
		}
		for _, used := range row.Domains {
			for _, domain := range domains {
				if strings.EqualFold(used, domain) {
					return dto.ErrDuplicateDomain
				}
			}
		}
	}
	return nil
}

func normalizeDomains(domains []string) entities.StringList {
	result := make(entities.StringList, 0, len(domains))
	seen := make(map[string]bool, len(domains))
	for _, domain := range domains {
		normalized := hostname(domain)
		if normalized == "" || seen[normalized] {
			continue
		}
		seen[normalized] = true
		result = append(result, normalized)
	}
	return result
}

// hostname acepta tanto un Origin ("https://app.x.com:443") como un Host
// ("app.x.com:8888") y devuelve solo el nombre en minúsculas.
func hostname(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") {
		if parsed, err := url.Parse(raw); err == nil {
			return parsed.Hostname()
		}
		return ""
	}
	if host, _, err := net.SplitHostPort(raw); err == nil {
		return host
	}
	return raw
}
