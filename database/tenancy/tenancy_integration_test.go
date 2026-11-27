package tenancy_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database"
	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/database/tenancy"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Test de fuga entre tenants contra un Postgres real (con PostGIS). Se salta si
// no hay base: TENANCY_TEST_DSN="host=localhost user=postgres password=... dbname=rutasegura_test port=5432"
func setupDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TENANCY_TEST_DSN")
	if dsn == "" {
		t.Skip("TENANCY_TEST_DSN no definido")
	}
	db, err := gorm.Open(postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Use(tenancy.Plugin{}); err != nil {
		t.Fatal(err)
	}
	db.Exec(`CREATE EXTENSION IF NOT EXISTS "uuid-ossp"`)
	db.Exec(`CREATE EXTENSION IF NOT EXISTS postgis`)
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func createTenant(t *testing.T, db *gorm.DB, slug string) uuid.UUID {
	t.Helper()
	row := entities.Tenant{Slug: slug + "-" + uuid.NewString()[:8], Name: slug}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row.ID
}

func TestTenantIsolation(t *testing.T) {
	db := setupDB(t)
	tenantA, tenantB := createTenant(t, db, "a"), createTenant(t, db, "b")
	ctxA := tenant.WithTenant(context.Background(), tenantA)
	ctxB := tenant.WithTenant(context.Background(), tenantB)
	platform := db.WithContext(tenant.WithPlatformScope(context.Background()))

	vehicleMake := entities.Make{MakeName: "Make " + uuid.NewString()}
	vehicleType := entities.VehicleType{TypeName: "Moto"}
	if err := platform.Create(&vehicleMake).Error; err != nil {
		t.Fatal(err)
	}
	if err := platform.Create(&vehicleType).Error; err != nil {
		t.Fatal(err)
	}
	model := entities.Model{ModelName: "XR", MakeID: vehicleMake.ID, VehicleTypeID: vehicleType.ID}
	if err := platform.Create(&model).Error; err != nil {
		t.Fatal(err)
	}

	ownerA := entities.User{Name: "A", Email: "same@test.com", Password: "x"}
	if err := db.WithContext(ctxA).Create(&ownerA).Error; err != nil {
		t.Fatalf("crear usuario en A: %v", err)
	}
	if ownerA.TenantID != tenantA {
		t.Fatalf("el plugin debería asignar tenant A, asignó %s", ownerA.TenantID)
	}

	ownerB := entities.User{Name: "B", Email: "same@test.com", Password: "x"}
	if err := db.WithContext(ctxB).Create(&ownerB).Error; err != nil {
		t.Fatalf("el mismo email en otro tenant debería permitirse: %v", err)
	}

	plate := "ABC-" + uuid.NewString()[:4]
	vehicleA := entities.Vehicle{Placa: &plate, UserID: ownerA.ID, ModelID: model.ID}
	if err := db.WithContext(ctxA).Create(&vehicleA).Error; err != nil {
		t.Fatalf("crear vehículo en A: %v", err)
	}

	t.Run("misma placa en otro tenant", func(t *testing.T) {
		vehicleB := entities.Vehicle{Placa: &plate, UserID: ownerB.ID, ModelID: model.ID}
		if err := db.WithContext(ctxB).Create(&vehicleB).Error; err != nil {
			t.Fatalf("debería permitirse: %v", err)
		}
	})

	t.Run("placa opcional", func(t *testing.T) {
		withoutPlate := entities.Vehicle{UserID: ownerB.ID, ModelID: model.ID}
		if err := db.WithContext(ctxB).Create(&withoutPlate).Error; err != nil {
			t.Fatalf("un vehículo sin placa debería poder guardarse: %v", err)
		}
	})

	t.Run("FK a usuario de otro tenant", func(t *testing.T) {
		otherPlate := "XYZ-" + uuid.NewString()[:4]
		foreign := entities.Vehicle{Placa: &otherPlate, UserID: ownerA.ID, ModelID: model.ID}
		err := db.WithContext(ctxB).Create(&foreign).Error
		if !errors.Is(err, tenancy.ErrForeignReference) {
			t.Fatalf("esperaba ErrForeignReference, obtuvo %v", err)
		}
	})

	t.Run("update a FK de otro tenant", func(t *testing.T) {
		err := db.WithContext(ctxA).Model(&entities.Vehicle{}).Where("id = ?", vehicleA.ID).Updates(map[string]any{"user_id": ownerB.ID}).Error
		if !errors.Is(err, tenancy.ErrForeignReference) {
			t.Fatalf("esperaba ErrForeignReference, obtuvo %v", err)
		}
	})

	t.Run("lectura aislada", func(t *testing.T) {
		var found entities.Vehicle
		err := db.WithContext(ctxB).Where("id = ?", vehicleA.ID).Take(&found).Error
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("B no debería ver el vehículo de A, err=%v", err)
		}
	})

	t.Run("Table con alias como la paginación", func(t *testing.T) {
		var count int64
		if err := db.WithContext(ctxB).Table("vehicles v").Where("v.id = ?", vehicleA.ID).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatal("Table(\"vehicles v\") debería filtrarse por tenant")
		}
	})

	t.Run("update y delete de otro tenant no afectan filas", func(t *testing.T) {
		result := db.WithContext(ctxB).Model(&entities.Vehicle{}).Where("id = ?", vehicleA.ID).Update("color", "rojo")
		if result.Error != nil || result.RowsAffected != 0 {
			t.Fatalf("update cruzado: rows=%d err=%v", result.RowsAffected, result.Error)
		}
		result = db.WithContext(ctxB).Where("id = ?", vehicleA.ID).Delete(&entities.Vehicle{})
		if result.Error != nil || result.RowsAffected != 0 {
			t.Fatalf("delete cruzado: rows=%d err=%v", result.RowsAffected, result.Error)
		}
	})

	t.Run("sin tenant falla cerrado", func(t *testing.T) {
		var rows []entities.Vehicle
		err := db.WithContext(context.Background()).Find(&rows).Error
		if !errors.Is(err, tenant.ErrMissingTenant) {
			t.Fatalf("esperaba ErrMissingTenant, obtuvo %v", err)
		}
	})

	t.Run("catálogo compartido", func(t *testing.T) {
		code := "C-" + uuid.NewString()[:6]
		system := entities.AlarmType{Code: code, Name: "sistema"}
		if err := platform.Create(&system).Error; err != nil {
			t.Fatal(err)
		}
		own := entities.AlarmType{Code: "OWN-" + code, Name: "propio de A"}
		if err := db.WithContext(ctxA).Create(&own).Error; err != nil {
			t.Fatal(err)
		}

		var visibleToB []entities.AlarmType
		if err := db.WithContext(ctxB).Where("code IN ?", []string{code, own.Code}).Find(&visibleToB).Error; err != nil {
			t.Fatal(err)
		}
		if len(visibleToB) != 1 || visibleToB[0].Code != code {
			t.Fatalf("B debería ver solo el del sistema, vio %d", len(visibleToB))
		}

		result := db.WithContext(ctxA).Model(&entities.AlarmType{}).Where("id = ?", system.ID).Update("name", "hackeado")
		if result.Error != nil || result.RowsAffected != 0 {
			t.Fatalf("un tenant no debería modificar el catálogo del sistema: rows=%d err=%v", result.RowsAffected, result.Error)
		}
	})
}
