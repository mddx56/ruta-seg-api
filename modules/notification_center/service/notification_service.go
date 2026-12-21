package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/repository"
	tenantService "github.com/Caknoooo/go-gin-clean-starter/modules/tenant/service"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/utils"
	providerWS "github.com/Caknoooo/go-gin-clean-starter/providers/websocket"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/gorm"
)

const (
	defaultPerPage = 20
	maxPerPage     = 100
)

type NotificationCenterService interface {
	FindMine(ctx context.Context, userID uuid.UUID, filter dto.NotificationFilter) (dto.NotificationPageResponse, error)
	CountUnread(ctx context.Context, userID uuid.UUID) (int64, error)
	MarkRead(ctx context.Context, id uuid.UUID, userID uuid.UUID) error
	MarkAllRead(ctx context.Context, userID uuid.UUID) (int64, error)

	FindMyPreferences(ctx context.Context, userID uuid.UUID) ([]dto.PreferenceResponse, error)
	UpdateMyPreferences(ctx context.Context, userID uuid.UUID, req dto.UpdatePreferencesRequest) ([]dto.PreferenceResponse, error)

	// Notify respeta tipo y preferencias, guarda, avisa por WebSocket y manda la push por el
	// servicio HTTP externo. Saved=false sin error cuando el tipo está apagado o el usuario lo desactivó.
	Notify(ctx context.Context, input dto.NotifyInput) (dto.NotifyResult, error)
	// NotifyDeviceEvent arma título y mensaje con la placa y el modelo, y delega en Notify.
	NotifyDeviceEvent(ctx context.Context, input dto.DeviceEventInput) (dto.NotifyResult, error)
}

type notificationService struct {
	repo           repository.UserNotificationRepository
	typeRepo       repository.NotificationTypeRepository
	preferenceRepo repository.PreferenceRepository
	tenants        tenantService.TenantService
	wsService      providerWS.WebsocketService
	push           ExternalPushClient
}

func NewNotificationCenterService(injector *do.Injector) (NotificationCenterService, error) {
	wsSvc, _ := do.Invoke[providerWS.WebsocketService](injector)
	return &notificationService{
		repo:           do.MustInvoke[repository.UserNotificationRepository](injector),
		typeRepo:       do.MustInvoke[repository.NotificationTypeRepository](injector),
		preferenceRepo: do.MustInvoke[repository.PreferenceRepository](injector),
		tenants:        do.MustInvoke[tenantService.TenantService](injector),
		wsService:      wsSvc,
		push:           NewExternalPushClient(),
	}, nil
}

func (s *notificationService) FindMine(ctx context.Context, userID uuid.UUID, filter dto.NotificationFilter) (dto.NotificationPageResponse, error) {
	if err := s.normalizeFilter(ctx, &filter); err != nil {
		return dto.NotificationPageResponse{}, err
	}

	notifications, total, err := s.repo.FindPageByUser(ctx, userID, filter)
	if err != nil {
		return dto.NotificationPageResponse{}, err
	}

	items := make([]dto.NotificationResponse, 0, len(notifications))
	for _, notification := range notifications {
		items = append(items, toResponse(notification))
	}
	return dto.NotificationPageResponse{Items: items, Total: total, Page: filter.Page, PerPage: filter.PerPage}, nil
}

func (s *notificationService) normalizeFilter(ctx context.Context, filter *dto.NotificationFilter) error {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PerPage < 1 {
		filter.PerPage = defaultPerPage
	}
	if filter.PerPage > maxPerPage {
		filter.PerPage = maxPerPage
	}

	if code := strings.TrimSpace(filter.Type); code != "" {
		notificationType, err := s.typeRepo.FindByCode(ctx, strings.ToUpper(code))
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return dto.ErrNotificationTypeNotFound
			}
			return err
		}
		filter.NotificationTypeID = &notificationType.ID
	}

	from, err := parseFilterTime(filter.From, false)
	if err != nil {
		return err
	}
	to, err := parseFilterTime(filter.To, true)
	if err != nil {
		return err
	}
	filter.FromTime, filter.ToTime = from, to
	return nil
}

// parseFilterTime: una fecha sin hora como "to" incluye todo ese día.
func parseFilterTime(raw string, isEnd bool) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed, nil
	}
	parsed, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil, fmt.Errorf("%w %q: usar YYYY-MM-DD o RFC3339", dto.ErrInvalidDateFilter, raw)
	}
	if isEnd {
		parsed = parsed.AddDate(0, 0, 1)
	}
	return &parsed, nil
}

func (s *notificationService) CountUnread(ctx context.Context, userID uuid.UUID) (int64, error) {
	return s.repo.CountUnread(ctx, userID)
}

func (s *notificationService) MarkRead(ctx context.Context, id uuid.UUID, userID uuid.UUID) error {
	found, err := s.repo.MarkRead(ctx, id, userID)
	if err != nil {
		return err
	}
	if !found {
		return dto.ErrNotificationNotFound
	}
	return nil
}

func (s *notificationService) MarkAllRead(ctx context.Context, userID uuid.UUID) (int64, error) {
	return s.repo.MarkAllRead(ctx, userID)
}

func (s *notificationService) FindMyPreferences(ctx context.Context, userID uuid.UUID) ([]dto.PreferenceResponse, error) {
	types, err := s.typeRepo.FindAll(ctx, true)
	if err != nil {
		return nil, err
	}
	preferences, err := s.preferenceRepo.FindByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	enabledByType := make(map[uuid.UUID]bool, len(preferences))
	for _, preference := range preferences {
		enabledByType[preference.NotificationTypeID] = preference.Enabled
	}

	responses := make([]dto.PreferenceResponse, 0, len(types))
	for _, notificationType := range types {
		enabled, hasPreference := enabledByType[notificationType.ID]
		if !hasPreference {
			enabled = notificationType.DefaultEnabled
		}
		responses = append(responses, dto.PreferenceResponse{
			NotificationTypeID: notificationType.ID,
			Code:               notificationType.Code,
			Name:               notificationType.Name,
			Description:        notificationType.Description,
			Level:              notificationType.Level,
			Mandatory:          notificationType.Mandatory,
			Enabled:            enabled || notificationType.Mandatory,
		})
	}
	return responses, nil
}

// UpdateMyPreferences valida todo antes de escribir, para no dejar cambios a medias.
// Una preferencia igual al default del tipo se borra: así un cambio de default llega a quien nunca lo tocó.
func (s *notificationService) UpdateMyPreferences(ctx context.Context, userID uuid.UUID, req dto.UpdatePreferencesRequest) ([]dto.PreferenceResponse, error) {
	types := make(map[uuid.UUID]entities.NotificationType, len(req.Preferences))
	for _, item := range req.Preferences {
		notificationType, err := s.typeRepo.FindByID(ctx, item.NotificationTypeID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, dto.ErrNotificationTypeNotFound
			}
			return nil, err
		}
		if !notificationType.Status {
			return nil, dto.ErrNotificationTypeInactive
		}
		if notificationType.Mandatory && !*item.Enabled {
			return nil, dto.ErrMandatoryNotification
		}
		types[item.NotificationTypeID] = notificationType
	}

	for _, item := range req.Preferences {
		notificationType := types[item.NotificationTypeID]
		var err error
		if *item.Enabled == notificationType.DefaultEnabled {
			err = s.preferenceRepo.Delete(ctx, userID, notificationType.ID)
		} else {
			err = s.preferenceRepo.Upsert(ctx, &entities.NotificationPreference{
				UserID:             userID,
				NotificationTypeID: notificationType.ID,
				Enabled:            *item.Enabled,
				UpdatedAt:          time.Now(),
			})
		}
		if err != nil {
			return nil, err
		}
	}

	return s.FindMyPreferences(ctx, userID)
}

func (s *notificationService) Notify(ctx context.Context, input dto.NotifyInput) (dto.NotifyResult, error) {
	notificationType, err := s.findType(ctx, input.Code)
	if err != nil {
		return dto.NotifyResult{}, err
	}
	if !notificationType.Status {
		return dto.NotifyResult{SkippedReason: dto.SkippedTypeDisabled}, nil
	}

	enabled, err := s.isEnabledFor(ctx, input.UserID, notificationType)
	if err != nil {
		return dto.NotifyResult{}, err
	}
	if !enabled {
		return dto.NotifyResult{SkippedReason: dto.SkippedUserDisabled}, nil
	}

	var dataJSON *string
	if len(input.Data) > 0 {
		if encoded, err := json.Marshal(input.Data); err == nil {
			text := string(encoded)
			dataJSON = &text
		}
	}
	occurredAt := input.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now()
	}

	notification := entities.UserNotification{
		UserID:             input.UserID,
		NotificationTypeID: notificationType.ID,
		NotificationType:   &notificationType,
		VehicleID:          input.VehicleID,
		Level:              notificationType.Level,
		Title:              input.Title,
		Message:            input.Message,
		Data:               dataJSON,
		OccurredAt:         occurredAt,
	}
	if err := s.repo.Create(ctx, &notification); err != nil {
		return dto.NotifyResult{}, err
	}

	s.broadcastWS(ctx, input.UserID, notification)

	result := dto.NotifyResult{Saved: true}
	if err := s.sendPush(ctx, input, notificationType); err != nil {
		result.PushError = err.Error()
	} else {
		result.PushSent = true
	}
	return result, nil
}

func (s *notificationService) NotifyDeviceEvent(ctx context.Context, input dto.DeviceEventInput) (dto.NotifyResult, error) {
	notificationType, err := s.findType(ctx, input.Code)
	if err != nil {
		return dto.NotifyResult{}, err
	}

	vehicle, err := s.repo.FindVehicleSummary(ctx, input.VehicleID)
	if err != nil {
		return dto.NotifyResult{}, err
	}
	occurredAt := input.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now()
	}
	title, message := deviceEventText(notificationType, vehicle.Label(), input.Data, occurredAt)

	data := make(map[string]string, len(input.Data)+2)
	for key, value := range input.Data {
		data[key] = value
	}
	data["plate"] = vehicle.Plate
	data["model"] = vehicle.ModelName()

	vehicleID := input.VehicleID
	return s.Notify(ctx, dto.NotifyInput{
		UserID:     input.UserID,
		Code:       input.Code,
		Title:      title,
		Message:    message,
		VehicleID:  &vehicleID,
		Data:       data,
		OccurredAt: input.OccurredAt,
	})
}

// deviceEventText: los textos conocidos replican los que mandaba motos-socket; un tipo nuevo usa su nombre.
func deviceEventText(notificationType entities.NotificationType, vehicleLabel string, data map[string]string, occurredAt time.Time) (string, string) {
	switch notificationType.Code {
	case entities.NotificationLowInternalBattery:
		return "🔋 Batería interna baja", fmt.Sprintf("%s reporta batería interna en %s%%.", vehicleLabel, data["battery_pct"])
	case entities.NotificationPowerDisconnected:
		return "🚨 Batería desconectada", fmt.Sprintf("%s reporta la corriente desconectada.", vehicleLabel)
	case entities.NotificationIgnitionOn:
		return "Vehículo encendido", fmt.Sprintf("%s fue encendido a las %s.", vehicleLabel, occurredAt.In(utils.BoliviaLocation).Format("15:04"))
	case entities.NotificationMovingWhileOff:
		return "⚠️ Movimiento con el vehículo apagado", fmt.Sprintf("%s se está moviendo con el motor apagado.", vehicleLabel)
	case entities.NotificationSpeedExceeded:
		return "🚨 Exceso de velocidad", fmt.Sprintf("%s circula a %s km/h (límite %s km/h).", vehicleLabel, data["speed"], data["limit"])
	case entities.NotificationGeofenceEnter:
		return "📍 Entró a una geocerca", fmt.Sprintf("%s entró a %s.", vehicleLabel, data["geofence"])
	case entities.NotificationGeofenceExit:
		return "📍 Salió de una geocerca", fmt.Sprintf("%s salió de %s.", vehicleLabel, data["geofence"])
	case entities.NotificationOutOfSchedule:
		return "🕒 Movimiento fuera de horario", fmt.Sprintf("%s se mueve a %s km/h fuera del horario permitido (%s).", vehicleLabel, data["speed"], data["window"])
	default:
		return notificationType.Name, fmt.Sprintf("%s: %s.", vehicleLabel, notificationType.Name)
	}
}

func (s *notificationService) findType(ctx context.Context, code string) (entities.NotificationType, error) {
	notificationType, err := s.typeRepo.FindByCode(ctx, code)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return notificationType, fmt.Errorf("%w: %s", dto.ErrNotificationTypeNotFound, code)
	}
	return notificationType, err
}

func (s *notificationService) isEnabledFor(ctx context.Context, userID uuid.UUID, notificationType entities.NotificationType) (bool, error) {
	if notificationType.Mandatory {
		return true, nil
	}
	preference, err := s.preferenceRepo.FindOne(ctx, userID, notificationType.ID)
	if err != nil {
		return false, err
	}
	if preference == nil {
		return notificationType.DefaultEnabled, nil
	}
	return preference.Enabled, nil
}

func (s *notificationService) sendPush(ctx context.Context, input dto.NotifyInput, notificationType entities.NotificationType) error {
	current, err := s.tenants.Current(ctx)
	if err != nil {
		return err
	}
	apiKey := ""
	if current.NotificationsAPIKey != nil {
		apiKey = *current.NotificationsAPIKey
	}

	data := make(map[string]string, len(input.Data)+1)
	for key, value := range input.Data {
		data[key] = value
	}
	data["type"] = notificationType.Code

	return s.push.Send(ctx, ExternalPushMessage{
		APIKey:   apiKey,
		UserID:   input.UserID.String(),
		Title:    input.Title,
		Body:     input.Message,
		Priority: pushPriority(notificationType.Level),
		Data:     data,
	})
}

func (s *notificationService) broadcastWS(ctx context.Context, userID uuid.UUID, notification entities.UserNotification) {
	if s.wsService == nil {
		return
	}

	event := struct {
		Event string                   `json:"event"`
		Data  dto.NotificationResponse `json:"data"`
	}{
		Event: "USER_NOTIFICATION",
		Data:  toResponse(notification),
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return
	}

	s.wsService.BroadcastToUsers(ctx, []string{userID.String()}, payload)
}

func toResponse(notification entities.UserNotification) dto.NotificationResponse {
	response := dto.NotificationResponse{
		ID:         notification.ID,
		Level:      notification.Level,
		Title:      notification.Title,
		Message:    notification.Message,
		Data:       notification.Data,
		Read:       notification.ReadAt != nil,
		ReadAt:     notification.ReadAt,
		OccurredAt: notification.OccurredAt,
		CreatedAt:  notification.CreatedAt,
	}
	if notification.NotificationType != nil {
		response.Type = notification.NotificationType.Code
		response.TypeName = notification.NotificationType.Name
	}
	if notification.Vehicle != nil {
		response.Vehicle = &dto.NotificationVehicle{ID: notification.Vehicle.ID, Placa: notification.Vehicle.PlateText()}
	}
	return response
}
