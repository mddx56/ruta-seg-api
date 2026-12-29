package tests

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/database/tenancy"
	"github.com/Caknoooo/go-gin-clean-starter/modules/app_version/repository"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/constants"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"github.com/samber/do"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type statement struct {
	sql  string
	vars []any
}

// newRepository arma el repositorio en DryRun: genera el SQL con el plugin de tenancy sin conectarse a una base.
func newRepository(t *testing.T) (repository.AppVersionRepository, *statement) {
	t.Helper()
	connection, err := sql.Open("pgx", "")
	if err != nil {
		t.Fatal(err)
	}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{
		DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Use(tenancy.Plugin{}); err != nil {
		t.Fatal(err)
	}

	last := &statement{}
	record := func(db *gorm.DB) { *last = statement{db.Statement.SQL.String(), db.Statement.Vars} }
	callbacks := db.Callback()
	for _, err := range []error{
		callbacks.Query().After("gorm:query").Register("test:record", record),
		callbacks.Update().After("gorm:update").Register("test:record", record),
		callbacks.Delete().After("gorm:delete").Register("test:record", record),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	injector := do.New()
	do.ProvideNamedValue(injector, constants.DB, db)
	repo, err := repository.NewAppVersionRepository(injector)
	if err != nil {
		t.Fatal(err)
	}
	return repo, last
}

var operations = []struct {
	name string
	run  func(context.Context, repository.AppVersionRepository) error
}{
	{"última versión", func(ctx context.Context, repo repository.AppVersionRepository) error {
		_, err := repo.GetLatestVersion(ctx, nil)
		return err
	}},
	{"listado", func(ctx context.Context, repo repository.AppVersionRepository) error {
		_, err := repo.GetAll(ctx, nil)
		return err
	}},
	{"por id", func(ctx context.Context, repo repository.AppVersionRepository) error {
		_, err := repo.GetById(ctx, nil, 1)
		return err
	}},
	{"cambio de estado", func(ctx context.Context, repo repository.AppVersionRepository) error {
		return repo.ChangeStatus(ctx, nil, 1)
	}},
	{"borrado", func(ctx context.Context, repo repository.AppVersionRepository) error {
		return repo.Delete(ctx, nil, 1)
	}},
}

func TestAppVersionQueriesAreScopedByTenant(t *testing.T) {
	tenantID := uuid.New()

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			repo, last := newRepository(t)

			// En DryRun no hay filas, así que el error del resultado no interesa aquí.
			_ = operation.run(tenant.WithTenant(context.Background(), tenantID), repo)

			if !strings.Contains(last.sql, `"tenant_id"`) || !slices.Contains(last.vars, any(tenantID)) {
				t.Errorf("sin filtro de tenant: %s %v", last.sql, last.vars)
			}
		})
	}
}

func TestAppVersionWithoutTenantFails(t *testing.T) {
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			repo, _ := newRepository(t)

			if err := operation.run(context.Background(), repo); !errors.Is(err, tenant.ErrMissingTenant) {
				t.Errorf("error = %v, se esperaba %v", err, tenant.ErrMissingTenant)
			}
		})
	}
}

func TestAppVersionCreateTenant(t *testing.T) {
	tenantID := uuid.New()

	tests := []struct {
		name    string
		given   uuid.UUID
		wantErr bool
	}{
		{name: "toma el tenant del contexto"},
		{name: "rechaza el de otra empresa", given: uuid.New(), wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo, _ := newRepository(t)

			created, err := repo.Create(tenant.WithTenant(context.Background(), tenantID), nil, entities.AppVersion{TenantID: test.given})

			if (err != nil) != test.wantErr {
				t.Fatalf("error = %v, wantErr %t", err, test.wantErr)
			}
			if !test.wantErr && created.TenantID != tenantID {
				t.Errorf("tenant = %s, se esperaba %s", created.TenantID, tenantID)
			}
		})
	}
}
