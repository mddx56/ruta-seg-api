package alarmengine

import (
	"context"
	"sync"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const rulesCacheTTL = 30 * time.Second

type cachedRules struct {
	rules   []Rule
	expires time.Time
}

// GormRuleSource lee las reglas activas del tenant y las cachea unos segundos para no consultar
// la base con cada posición. Invalidate fuerza la recarga cuando una regla cambia en este proceso.
type GormRuleSource struct {
	db    *gorm.DB
	mutex sync.RWMutex
	cache map[uuid.UUID]cachedRules
}

func NewGormRuleSource(db *gorm.DB) *GormRuleSource {
	return &GormRuleSource{db: db, cache: make(map[uuid.UUID]cachedRules)}
}

func (s *GormRuleSource) Invalidate(tenantID uuid.UUID) {
	s.mutex.Lock()
	delete(s.cache, tenantID)
	s.mutex.Unlock()
}

func (s *GormRuleSource) ForTenant(ctx context.Context, tenantID uuid.UUID) ([]Rule, error) {
	s.mutex.RLock()
	entry, found := s.cache[tenantID]
	s.mutex.RUnlock()
	if found && time.Now().Before(entry.expires) {
		return entry.rules, nil
	}

	rules, err := s.load(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	s.mutex.Lock()
	s.cache[tenantID] = cachedRules{rules: rules, expires: time.Now().Add(rulesCacheTTL)}
	s.mutex.Unlock()
	return rules, nil
}

func (s *GormRuleSource) load(ctx context.Context, tenantID uuid.UUID) ([]Rule, error) {
	var stored []entities.AlarmRule
	if err := s.db.WithContext(ctx).
		Where("is_active = true AND status = true AND notification_type_code <> ''").
		Preload("Devices").
		Find(&stored).Error; err != nil {
		return nil, err
	}

	geofenceIDs := make([]uuid.UUID, 0)
	for _, rule := range stored {
		if rule.GeofenceID != nil {
			geofenceIDs = append(geofenceIDs, *rule.GeofenceID)
		}
	}
	geofences := make(map[uuid.UUID]entities.Geofence, len(geofenceIDs))
	if len(geofenceIDs) > 0 {
		var found []entities.Geofence
		if err := s.db.WithContext(ctx).
			Select("id", "name", "version").
			Where("id IN ? AND status = true", geofenceIDs).
			Find(&found).Error; err != nil {
			return nil, err
		}
		for _, geofence := range found {
			geofences[geofence.ID] = geofence
		}
	}

	rules := make([]Rule, 0, len(stored))
	for _, rule := range stored {
		snapshot := Rule{
			ID:       rule.ID,
			TenantID: tenantID,
			Name:     rule.Name,
			Code:     rule.NotificationTypeCode,
			IMEIs:    make(map[string]struct{}, len(rule.Devices)),
			Window:   newWindow(rule.TimeStart, rule.TimeEnd, rule.DaysOfWeek),
		}
		if rule.SpeedLimit != nil {
			snapshot.SpeedLimit = *rule.SpeedLimit
		}
		for _, device := range rule.Devices {
			snapshot.IMEIs[device.IMEI] = struct{}{}
		}
		if rule.GeofenceID != nil {
			geofence, active := geofences[*rule.GeofenceID]
			if !active {
				continue
			}
			snapshot.GeofenceID = geofence.ID
			snapshot.GeofenceName = geofence.Name
			snapshot.GeofenceVersion = geofence.Version
		}
		rules = append(rules, snapshot)
	}
	return rules, nil
}
