package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_type/cache"
	"github.com/Caknoooo/go-gin-clean-starter/modules/vehicle_type/dto"
	"github.com/google/uuid"
)

type stubRepo struct {
	mutex    sync.Mutex
	types    map[uuid.UUID]entities.VehicleType
	findAll  int
	failRead bool
}

func newStubRepo(types ...entities.VehicleType) *stubRepo {
	repo := &stubRepo{types: map[uuid.UUID]entities.VehicleType{}}
	for _, vehicleType := range types {
		repo.types[vehicleType.ID] = vehicleType
	}
	return repo
}

func (r *stubRepo) Create(_ context.Context, vehicleType *entities.VehicleType) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if vehicleType.ID == uuid.Nil {
		vehicleType.ID = uuid.New()
	}
	vehicleType.Status = true
	r.types[vehicleType.ID] = *vehicleType
	return nil
}

func (r *stubRepo) Update(_ context.Context, vehicleType *entities.VehicleType) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.types[vehicleType.ID] = *vehicleType
	return nil
}

func (r *stubRepo) ChangeStatus(_ context.Context, id uuid.UUID) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	vehicleType := r.types[id]
	vehicleType.Status = !vehicleType.Status
	r.types[id] = vehicleType
	return nil
}

func (r *stubRepo) FindAll(context.Context) ([]entities.VehicleType, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.findAll++
	if r.failRead {
		return nil, errors.New("base caída")
	}
	var result []entities.VehicleType
	for _, vehicleType := range r.types {
		if vehicleType.Status {
			result = append(result, vehicleType)
		}
	}
	return result, nil
}

func (r *stubRepo) FindByID(_ context.Context, id uuid.UUID) (entities.VehicleType, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	vehicleType, ok := r.types[id]
	if !ok || !vehicleType.Status {
		return entities.VehicleType{}, errors.New("no encontrado")
	}
	return vehicleType, nil
}

func (r *stubRepo) FindByCode(_ context.Context, code string) (entities.VehicleType, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	for _, vehicleType := range r.types {
		if vehicleType.Status && vehicleType.Code != nil && *vehicleType.Code == code {
			return vehicleType, nil
		}
	}
	return entities.VehicleType{}, errors.New("no encontrado")
}

func active(name, code string) entities.VehicleType {
	return entities.VehicleType{ID: uuid.New(), TypeName: name, Code: &code, Color: "#111111", Timestamp: entities.Timestamp{Status: true}}
}

func strPtr(value string) *string { return &value }

func newService(repo *stubRepo) (VehicleTypeService, *cache.MemoryStore) {
	store := cache.NewMemoryStore()
	return NewVehicleTypeServiceWith(repo, cache.NewCatalog(store)), store
}

func TestFindAllIsServedFromCacheAfterFirstRead(t *testing.T) {
	repo := newStubRepo(active("Bus", "BUS"), active("Moto", "MOTO"))
	service, _ := newService(repo)

	for i := 0; i < 5; i++ {
		items, err := service.FindAll(context.Background())
		if err != nil || len(items) != 2 {
			t.Fatalf("lectura %d: %v, %d tipos", i, err, len(items))
		}
	}
	if repo.findAll != 1 {
		t.Fatalf("la base debía consultarse una sola vez, fueron %d", repo.findAll)
	}
}

func TestEveryWriteInvalidatesTheCache(t *testing.T) {
	bus := active("Bus", "BUS")
	repo := newStubRepo(bus)
	service, _ := newService(repo)
	ctx := context.Background()

	_, _ = service.FindAll(ctx)

	created, err := service.Create(ctx, dto.VehicleTypeCreateRequest{TypeName: "Camión", Color: strPtr("#aa00ff")})
	if err != nil {
		t.Fatal(err)
	}
	items, _ := service.FindAll(ctx)
	if len(items) != 2 {
		t.Fatalf("después de crear se esperaban 2 tipos, hay %d", len(items))
	}

	if _, err := service.Update(ctx, dto.VehicleTypeUpdateRequest{ID: created.ID, IconWeb: strPtr("truck")}); err != nil {
		t.Fatal(err)
	}
	found, _ := service.FindByID(ctx, created.ID)
	if found.IconWeb == nil || *found.IconWeb != "truck" {
		t.Fatalf("la edición no se vio en la lectura siguiente: %+v", found)
	}

	if err := service.ChangeStatus(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	items, _ = service.FindAll(ctx)
	if len(items) != 1 {
		t.Fatalf("un tipo desactivado no debe listarse, hay %d", len(items))
	}
}

func TestCreateValidatesAndNormalizesFields(t *testing.T) {
	service, _ := newService(newStubRepo())
	ctx := context.Background()

	created, err := service.Create(ctx, dto.VehicleTypeCreateRequest{
		TypeName: "Bus", IconWeb: strPtr(" bus "), IconMobile: strPtr("directions_bus"), Color: strPtr("#2563eb"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Color != "#2563EB" || *created.IconWeb != "bus" || *created.IconMobile != "directions_bus" {
		t.Fatalf("no se normalizó: %+v", created)
	}

	withoutColor, err := service.Create(ctx, dto.VehicleTypeCreateRequest{TypeName: "Sin color"})
	if err != nil || withoutColor.Color != DefaultColor {
		t.Fatalf("el color por defecto debía ser %s: %+v, %v", DefaultColor, withoutColor, err)
	}

	for name, req := range map[string]dto.VehicleTypeCreateRequest{
		"icono con espacio":     {TypeName: "x", IconWeb: strPtr("mi icono")},
		"icono con símbolos":    {TypeName: "x", IconMobile: strPtr("<script>")},
		"icono muy largo":       {TypeName: "x", IconWeb: strPtr("a123456789a123456789a123456789a123456789a123456789a123456789a1234")},
		"color sin almohadilla": {TypeName: "x", Color: strPtr("2563eb")},
		"color corto":           {TypeName: "x", Color: strPtr("#fff")},
		"color vacío":           {TypeName: "x", Color: strPtr("")},
	} {
		if _, err := service.Create(ctx, req); !errors.Is(err, dto.ErrInvalidIcon) && !errors.Is(err, dto.ErrInvalidColor) {
			t.Errorf("%s debía rechazarse, llegó %v", name, err)
		}
	}
}

func TestUpdateKeepsMissingFieldsAndClearsEmptyIcon(t *testing.T) {
	bus := active("Bus", "BUS")
	bus.IconWeb = strPtr("bus")
	bus.IconMobile = strPtr("directions_bus")
	service, _ := newService(newStubRepo(bus))
	ctx := context.Background()

	updated, err := service.Update(ctx, dto.VehicleTypeUpdateRequest{ID: bus.ID, Color: strPtr("#00ff00")})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Color != "#00FF00" || *updated.IconWeb != "bus" || *updated.IconMobile != "directions_bus" {
		t.Fatalf("lo que no se envió no debía cambiar: %+v", updated)
	}

	cleared, err := service.Update(ctx, dto.VehicleTypeUpdateRequest{ID: bus.ID, IconWeb: strPtr("")})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.IconWeb != nil || *cleared.IconMobile != "directions_bus" {
		t.Fatalf("el icono vacío debía quitar solo el icono web: %+v", cleared)
	}
}

func TestFindByIDAndCodeUseTheCachedList(t *testing.T) {
	bus := active("Bus", "BUS")
	repo := newStubRepo(bus)
	service, _ := newService(repo)
	ctx := context.Background()

	_, _ = service.FindAll(ctx)
	if byID, err := service.FindByID(ctx, bus.ID); err != nil || byID.TypeName != "Bus" {
		t.Fatalf("por id: %+v, %v", byID, err)
	}
	if byCode, err := service.FindByCode(ctx, "BUS"); err != nil || byCode.ID != bus.ID {
		t.Fatalf("por código: %+v, %v", byCode, err)
	}
	if repo.findAll != 1 {
		t.Fatalf("no debían volver a la base, consultas: %d", repo.findAll)
	}
	if _, err := service.FindByID(ctx, uuid.New()); err == nil {
		t.Fatal("un id inexistente debe devolver error")
	}
}

func TestWorksWithoutAStoreAndWhenTheCacheIsEmptyUnderConcurrency(t *testing.T) {
	repo := newStubRepo(active("Bus", "BUS"))
	withoutStore := NewVehicleTypeServiceWith(repo, cache.NewCatalog(nil))
	for i := 0; i < 3; i++ {
		if items, err := withoutStore.FindAll(context.Background()); err != nil || len(items) != 1 {
			t.Fatalf("sin almacén debe leer de la base: %v, %d", err, len(items))
		}
	}
	if repo.findAll != 3 {
		t.Fatalf("sin almacén cada lectura va a la base, fueron %d", repo.findAll)
	}

	shared, _ := newService(newStubRepo(active("Bus", "BUS")))
	var group sync.WaitGroup
	for i := 0; i < 20; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := shared.FindAll(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
}

func TestDatabaseErrorIsReportedAndNotCached(t *testing.T) {
	repo := newStubRepo(active("Bus", "BUS"))
	repo.failRead = true
	service, store := newService(repo)

	if _, err := service.FindAll(context.Background()); err == nil {
		t.Fatal("se esperaba el error de la base")
	}
	if _, ok := store.Get(context.Background(), cache.CatalogKey); ok {
		t.Fatal("un error no debe quedar guardado en la caché")
	}
	repo.failRead = false
	if items, err := service.FindAll(context.Background()); err != nil || len(items) != 1 {
		t.Fatalf("al recuperarse la base debe responder: %v, %d", err, len(items))
	}
}
