package tenancy_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/database/tenancy"
	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Driver SQL mínimo que registra las consultas: permite probar el plugin sin una base real.
type recordingDriver struct {
	mutex   sync.Mutex
	queries []string
}

func (d *recordingDriver) Open(string) (driver.Conn, error) { return &recordingConn{owner: d}, nil }

func (d *recordingDriver) record(query string) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.queries = append(d.queries, strings.Join(strings.Fields(query), " "))
}

type recordingConn struct{ owner *recordingDriver }

func (c *recordingConn) Prepare(query string) (driver.Stmt, error) {
	return &recordingStmt{owner: c.owner, query: query}, nil
}
func (c *recordingConn) Close() error              { return nil }
func (c *recordingConn) Begin() (driver.Tx, error) { return recordingTx{}, nil }

type recordingTx struct{}

func (recordingTx) Commit() error   { return nil }
func (recordingTx) Rollback() error { return nil }

type recordingStmt struct {
	owner *recordingDriver
	query string
}

func (*recordingStmt) Close() error  { return nil }
func (*recordingStmt) NumInput() int { return -1 }
func (s *recordingStmt) Exec([]driver.Value) (driver.Result, error) {
	s.owner.record(s.query)
	return driver.RowsAffected(1), nil
}
func (s *recordingStmt) Query([]driver.Value) (driver.Rows, error) {
	s.owner.record(s.query)
	return &countRows{}, nil
}

type countRows struct{ done bool }

func (*countRows) Columns() []string { return []string{"count"} }
func (*countRows) Close() error      { return nil }
func (r *countRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = int64(1)
	return nil
}

// Regresión: la verificación de referencias de un UPDATE heredaba el WHERE del propio UPDATE
// (id = <regla> AND id = <geocerca>), por lo que nunca encontraba la fila referenciada.
func TestVerifyReferencesIgnoresWhereOfUpdate(t *testing.T) {
	recorder := &recordingDriver{}
	driverName := fmt.Sprintf("recording-%s", uuid.NewString())
	sql.Register(driverName, recorder)
	sqlDB, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatal(err)
	}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Use(tenancy.Plugin{}); err != nil {
		t.Fatal(err)
	}

	ctx := tenant.WithTenant(context.Background(), uuid.New())
	geofenceID := uuid.New()
	rule := &entities.AlarmRule{ID: uuid.New(), Name: "x", NotificationTypeCode: "GEOFENCE_EXIT", GeofenceID: &geofenceID, DaysOfWeek: 127, IsActive: true}

	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Model(&entities.AlarmRule{}).Where("id = ?", rule.ID).
			Select("name", "geofence_id", "days_of_week", "is_active").
			Updates(rule).Error
	})
	if err != nil {
		t.Fatal(err)
	}

	var verification string
	for _, query := range recorder.queries {
		if strings.Contains(query, `FROM "geofences"`) {
			verification = query
		}
	}
	if verification == "" {
		t.Fatalf("no se verificó la geocerca; consultas: %v", recorder.queries)
	}
	if strings.Contains(verification, "WHERE id = $") || !strings.Contains(verification, `"id" = $`) {
		t.Fatalf("la verificación no debe heredar el WHERE del UPDATE: %s", verification)
	}
}
