package alarmengine

import (
	"context"
	"encoding/json"
	"log"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	mapsservice "github.com/Caknoooo/go-gin-clean-starter/modules/maps/service"
	notificationdto "github.com/Caknoooo/go-gin-clean-starter/modules/notification_center/dto"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Notifier es el canal de entrega (el centro de notificaciones); el motor no sabe de push ni de preferencias.
type Notifier interface {
	NotifyDeviceEvent(ctx context.Context, input notificationdto.DeviceEventInput) (notificationdto.NotifyResult, error)
}

// EventRecorder guarda cada disparo como un evento y, si notify está activo, avisa al dueño.
// El evento se guarda aunque la notificación se omita por las preferencias del usuario o falle.
type EventRecorder struct {
	db       *gorm.DB
	notifier Notifier
	notify   bool
}

func NewEventRecorder(db *gorm.DB, notifier Notifier, notify bool) *EventRecorder {
	return &EventRecorder{db: db, notifier: notifier, notify: notify}
}

func (r *EventRecorder) Emit(ctx context.Context, event Event) {
	eventID := uuid.New()
	notified := r.deliver(ctx, eventID, event)

	record := entities.NotificationEvent{
		ID:         eventID,
		TypeCode:   event.Rule.Code,
		RuleID:     &event.Rule.ID,
		Imei:       event.Position.IMEI,
		Latitude:   event.Position.Latitude,
		Longitude:  event.Position.Longitude,
		Speed:      event.Position.Speed,
		OccurredAt: event.Position.At,
		Notified:   notified,
	}
	if event.Position.VehicleID != uuid.Nil {
		vehicleID := event.Position.VehicleID
		record.VehicleID = &vehicleID
	}
	if encoded, err := json.Marshal(r.eventData(event)); err == nil {
		text := string(encoded)
		record.Data = &text
	}

	if err := r.db.WithContext(ctx).Create(&record).Error; err != nil {
		log.Printf("[alarm-engine] no se pudo guardar el evento %s de %s: %v", event.Rule.Code, event.Position.IMEI, err)
	}
}

func (r *EventRecorder) eventData(event Event) map[string]string {
	data := make(map[string]string, len(event.Detection.Data)+1)
	for key, value := range event.Detection.Data {
		data[key] = value
	}
	data["rule"] = event.Rule.Name
	data["map_url"] = mapsservice.PlaceURL(event.Position.Latitude, event.Position.Longitude)
	return data
}

func (r *EventRecorder) deliver(ctx context.Context, eventID uuid.UUID, event Event) bool {
	if !r.notify || r.notifier == nil || event.Position.UserID == uuid.Nil {
		return false
	}

	data := r.eventData(event)
	data["event_id"] = eventID.String()
	result, err := r.notifier.NotifyDeviceEvent(ctx, notificationdto.DeviceEventInput{
		UserID:     event.Position.UserID,
		VehicleID:  event.Position.VehicleID,
		Code:       event.Rule.Code,
		Data:       data,
		OccurredAt: event.Position.At,
	})
	if err != nil {
		log.Printf("[alarm-engine] no se pudo notificar %s de %s: %v", event.Rule.Code, event.Position.IMEI, err)
		return false
	}
	return result.Saved
}
