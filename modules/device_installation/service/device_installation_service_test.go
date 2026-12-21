package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	auditService "github.com/Caknoooo/go-gin-clean-starter/modules/audit/service"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/dto"
	"github.com/Caknoooo/go-gin-clean-starter/modules/device_installation/repository"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/actor"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// fakeRepo serializa las transacciones con un mutex, como lo hacen los bloqueos FOR UPDATE, y descarta lo escrito si fn falla.
type fakeRepo struct {
	repository.DeviceInstallationRepository
	mu            sync.Mutex
	devices       map[string]*entities.Device
	vehicles      map[uuid.UUID]*entities.Vehicle
	installations []*entities.DeviceInstallation
}

func (r *fakeRepo) FindUserByID(context.Context, uuid.UUID) (*entities.User, error) {
	return &entities.User{}, nil
}

func (r *fakeRepo) Transaction(_ context.Context, fn func(tx repository.InstallationTx) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	tx := &fakeTx{repo: r}
	if err := fn(tx); err != nil {
		return err
	}
	r.installations = append(r.installations, tx.created...)
	return nil
}

type fakeTx struct {
	repo    *fakeRepo
	created []*entities.DeviceInstallation
	removed map[uuid.UUID]time.Time
}

func (t *fakeTx) DB() *gorm.DB { return nil }

func (t *fakeTx) LockDevice(imei string) (*entities.Device, error) {
	if device, ok := t.repo.devices[imei]; ok {
		return device, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (t *fakeTx) LockVehicle(id uuid.UUID) (*entities.Vehicle, error) {
	if vehicle, ok := t.repo.vehicles[id]; ok {
		return vehicle, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (t *fakeTx) LockInstallation(id uuid.UUID) (*entities.DeviceInstallation, error) {
	for _, installation := range t.repo.installations {
		if installation.InstallationID == id {
			copied := *installation
			return &copied, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (t *fakeTx) FindActiveByIMEI(imei string) (*entities.DeviceInstallation, error) {
	for _, installation := range t.repo.installations {
		if installation.Imei == imei && installation.RemovedAt == nil {
			return installation, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (t *fakeTx) FindActiveByVehicleID(vehicleID uuid.UUID) (*entities.DeviceInstallation, error) {
	for _, installation := range t.repo.installations {
		if installation.VehicleID == vehicleID && installation.RemovedAt == nil {
			return installation, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (t *fakeTx) Create(installation *entities.DeviceInstallation) error {
	installation.InstallationID = uuid.New()
	t.created = append(t.created, installation)
	return nil
}

func (t *fakeTx) MarkRemoved(id uuid.UUID, removedAt time.Time, reason *string) error {
	for _, installation := range t.repo.installations {
		if installation.InstallationID == id {
			installation.RemovedAt = &removedAt
			installation.RemovalReason = reason
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}

type fakeAudit struct {
	auditService.ChangeLogService
	err error
}

func (a *fakeAudit) RecordTx(context.Context, *gorm.DB, auditService.Entry) error { return a.err }

func newTestService(auditErr error) (*deviceInstallationService, *fakeRepo, uuid.UUID) {
	vehicleID := uuid.New()
	repo := &fakeRepo{
		devices:  map[string]*entities.Device{"111": {IMEI: "111", Timestamp: entities.Timestamp{Status: true}}},
		vehicles: map[uuid.UUID]*entities.Vehicle{vehicleID: {ID: vehicleID, Timestamp: entities.Timestamp{Status: true}}},
	}
	return &deviceInstallationService{repo: repo, log: &fakeAudit{err: auditErr}}, repo, vehicleID
}

var testActor = actor.Actor{UserID: uuid.New(), Role: "admin"}

func TestCreateRejectsInactiveDeviceAndVehicle(t *testing.T) {
	svc, repo, vehicleID := newTestService(nil)

	repo.devices["111"].Status = false
	if _, err := svc.Create(context.Background(), testActor, dto.DeviceInstallationCreateRequest{Imei: "111", VehicleID: vehicleID}); !errors.Is(err, ErrDeviceInactive) {
		t.Fatalf("dispositivo desactivado: %v", err)
	}

	repo.devices["111"].Status = true
	repo.vehicles[vehicleID].Status = false
	if _, err := svc.Create(context.Background(), testActor, dto.DeviceInstallationCreateRequest{Imei: "111", VehicleID: vehicleID}); !errors.Is(err, ErrVehicleInactive) {
		t.Fatalf("vehículo desactivado: %v", err)
	}
	if len(repo.installations) != 0 {
		t.Fatal("no debió guardarse ninguna instalación")
	}
}

func TestCreateRollsBackWhenAuditFails(t *testing.T) {
	auditErr := errors.New("audit down")
	svc, repo, vehicleID := newTestService(auditErr)

	_, err := svc.Create(context.Background(), testActor, dto.DeviceInstallationCreateRequest{Imei: "111", VehicleID: vehicleID})
	if !errors.Is(err, auditErr) {
		t.Fatalf("debió devolver el error de auditoría, no: %v", err)
	}
	if len(repo.installations) != 0 {
		t.Fatal("la instalación debió revertirse junto con la auditoría")
	}
}

func TestConcurrentInstallsOfSameDeviceCreateOnlyOne(t *testing.T) {
	svc, repo, vehicleID := newTestService(nil)
	otherVehicle := uuid.New()
	repo.vehicles[otherVehicle] = &entities.Vehicle{ID: otherVehicle, Timestamp: entities.Timestamp{Status: true}}

	const attempts = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	var successes, rejected int
	for i := 0; i < attempts; i++ {
		target := vehicleID
		if i%2 == 1 {
			target = otherVehicle
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Create(context.Background(), testActor, dto.DeviceInstallationCreateRequest{Imei: "111", VehicleID: target})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrDeviceAlreadyInstalled):
				rejected++
			default:
				t.Errorf("error inesperado: %v", err)
			}
		}()
	}
	wg.Wait()

	if successes != 1 || rejected != attempts-1 {
		t.Fatalf("éxitos=%d rechazos=%d, se esperaba 1 y %d", successes, rejected, attempts-1)
	}
}

func TestUninstallTwiceIsRejected(t *testing.T) {
	svc, _, vehicleID := newTestService(nil)
	created, err := svc.Create(context.Background(), testActor, dto.DeviceInstallationCreateRequest{Imei: "111", VehicleID: vehicleID})
	if err != nil {
		t.Fatal(err)
	}

	reason := "falla del equipo"
	if _, err := svc.Uninstall(context.Background(), testActor, created.InstallationID, dto.DeviceInstallationUninstallRequest{RemovalReason: &reason}); err != nil {
		t.Fatalf("primera desinstalación: %v", err)
	}
	if _, err := svc.Uninstall(context.Background(), testActor, created.InstallationID, dto.DeviceInstallationUninstallRequest{RemovalReason: &reason}); !errors.Is(err, ErrAlreadyUninstalled) {
		t.Fatalf("segunda desinstalación: %v", err)
	}
	if _, err := svc.Create(context.Background(), testActor, dto.DeviceInstallationCreateRequest{Imei: "111", VehicleID: vehicleID}); err != nil {
		t.Fatalf("tras desinstalar, el dispositivo debe quedar libre: %v", err)
	}
}
