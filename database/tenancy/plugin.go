// Package tenancy aplica el aislamiento por tenant a nivel de GORM: toda
// consulta, update o delete sobre una tabla registrada se filtra por
// tenant_id, y todo insert recibe el tenant del contexto.
//
// Las consultas Raw/Exec no pasan por aquí (GORM no permite reescribir SQL
// crudo); esas usan tenant.SQLFilter a mano.
package tenancy

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/Caknoooo/go-gin-clean-starter/pkg/tenant"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

type Mode int

const (
	// Strict: tenant_id NOT NULL; cada fila pertenece a un solo tenant.
	Strict Mode = iota + 1
	// Shared: tenant_id nullable; NULL = catálogo del sistema visible para todos,
	// con valor = propio del tenant. Solo se pueden modificar las propias.
	Shared
)

const column = "tenant_id"

// Tables es el registro de tablas con tenant_id. Agregar una tabla de negocio
// nueva aquí es obligatorio (ver Test de cobertura en tests/).
var Tables = map[string]Mode{
	"users":                    Strict,
	"app_versions":             Strict,
	"devices":                  Strict,
	"vehicles":                 Strict,
	"vehicle_photos":           Strict,
	"device_installations":     Strict,
	"groups":                   Strict,
	"geofences":                Strict,
	"alarm_rules":              Strict,
	"alarm_incidents":          Strict,
	"notification_events":      Strict,
	"micros.routes":            Strict,
	"micros.route_fares":       Strict,
	"micros.vehicle_routes":    Strict,
	"micros.laps":              Strict,
	"micros.fines":             Strict,
	"micros.notifications":     Strict,
	"notifications":            Strict,
	"notification_preferences": Strict,
	"alarm_types":              Shared,
	"micros.fine_types":        Shared,
}

type Plugin struct{}

func (Plugin) Name() string { return "tenancy" }

func (p Plugin) Initialize(db *gorm.DB) error {
	cb := db.Callback()
	if err := cb.Query().Before("gorm:query").Register("tenancy:query", scopeRead); err != nil {
		return err
	}
	if err := cb.Row().Before("gorm:row").Register("tenancy:row", scopeRead); err != nil {
		return err
	}
	if err := cb.Update().Before("gorm:update").Register("tenancy:update", scopeWrite); err != nil {
		return err
	}
	if err := cb.Delete().Before("gorm:delete").Register("tenancy:delete", scopeWrite); err != nil {
		return err
	}
	if err := cb.Update().Before("gorm:update").Register("tenancy:verify_refs_update", verifyReferences); err != nil {
		return err
	}
	if err := cb.Create().Before("gorm:create").Register("tenancy:verify_refs_create", verifyReferences); err != nil {
		return err
	}
	return cb.Create().Before("gorm:create").Register("tenancy:create", assignOnCreate)
}

// GuardedTables no tienen tenant_id propio pero sí FKs a tablas de tenant, así
// que sus inserts también verifican referencias (ej. agregar a un grupo un IMEI ajeno).
var GuardedTables = map[string]bool{
	"group_devices": true,
}

// ErrForeignReference se devuelve cuando un insert o update referencia una fila
// que no existe o que pertenece a otro tenant.
var ErrForeignReference = errors.New("referencia inválida: el registro relacionado no existe")

// verifyReferences comprueba que cada FK (belongs-to) hacia una tabla de tenant
// apunte a una fila visible para el tenant del contexto. Los IDs llegan desde el
// body de los requests y la FK de la base no sabe de tenants.
func verifyReferences(db *gorm.DB) {
	if db.Error != nil {
		return
	}
	stmt := db.Statement
	if stmt.Schema == nil || stmt.SQL.Len() > 0 {
		return
	}
	table := baseTable(stmt)
	if _, ok := Tables[table]; !ok && !GuardedTables[table] {
		return
	}
	if _, ok := tenant.FromContext(stmt.Context); !ok {
		return
	}

	for _, rel := range stmt.Schema.Relationships.BelongsTo {
		if _, ok := Tables[rel.FieldSchema.Table]; !ok || len(rel.References) != 1 {
			continue
		}
		reference := rel.References[0]
		if stmt.Omits != nil && containsField(stmt.Omits, reference.ForeignKey) {
			continue
		}
		values := referencedValues(stmt, reference.ForeignKey)
		if len(values) == 0 {
			continue
		}

		var count int64
		// El contexto va dentro de la misma Session: un WithContext aparte volvería a copiar el WHERE del UPDATE.
		err := db.Session(&gorm.Session{NewDB: true, Context: stmt.Context}).
			Table(rel.FieldSchema.Table).
			Where(clause.IN{Column: clause.Column{Name: reference.PrimaryKey.DBName}, Values: values}).
			Count(&count).Error
		if err != nil {
			_ = db.AddError(err)
			return
		}
		if count < int64(len(values)) {
			_ = db.AddError(fmt.Errorf("%w (%s)", ErrForeignReference, reference.ForeignKey.Name))
			return
		}
	}
}

// referencedValues junta los valores distintos y no vacíos de una FK desde lo que
// se va a escribir: el struct/slice de un Create o Save, o el map de un Updates.
func referencedValues(stmt *gorm.Statement, field *schema.Field) []any {
	seen := map[any]bool{}
	var values []any
	add := func(value any) {
		rv := reflect.ValueOf(value)
		for rv.IsValid() && rv.Kind() == reflect.Ptr {
			if rv.IsNil() {
				return
			}
			rv = rv.Elem()
		}
		if !rv.IsValid() || rv.IsZero() {
			return
		}
		normalized := rv.Interface()
		if !seen[normalized] {
			seen[normalized] = true
			values = append(values, normalized)
		}
	}

	switch dest := stmt.Dest.(type) {
	case map[string]any:
		for _, key := range []string{field.DBName, field.Name} {
			if value, ok := dest[key]; ok {
				add(value)
			}
		}
		return values
	}

	rv := reflect.Indirect(reflect.ValueOf(stmt.Dest))
	switch rv.Kind() {
	case reflect.Struct:
		if rv.Type() == stmt.Schema.ModelType {
			value, _ := field.ValueOf(stmt.Context, rv)
			add(value)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			element := reflect.Indirect(rv.Index(i))
			if element.Kind() == reflect.Struct && element.Type() == stmt.Schema.ModelType {
				value, _ := field.ValueOf(stmt.Context, element)
				add(value)
			}
		}
	}
	return values
}

func containsField(names []string, field *schema.Field) bool {
	for _, name := range names {
		if name == field.Name || name == field.DBName {
			return true
		}
	}
	return false
}

func scopeRead(db *gorm.DB) { applyScope(db, true) }

func scopeWrite(db *gorm.DB) { applyScope(db, false) }

func applyScope(db *gorm.DB, isRead bool) {
	if db.Error != nil {
		return
	}
	stmt := db.Statement
	if stmt.SQL.Len() > 0 {
		return
	}
	mode, ok := Tables[baseTable(stmt)]
	if !ok || tenant.IsPlatform(stmt.Context) {
		return
	}
	id, ok := tenant.FromContext(stmt.Context)
	if !ok {
		_ = db.AddError(fmt.Errorf("%w: tabla %s", tenant.ErrMissingTenant, baseTable(stmt)))
		return
	}

	col := clause.Column{Table: clause.CurrentTable, Name: column}
	var expr clause.Expression = clause.Eq{Column: col, Value: id}
	if mode == Shared && isRead {
		expr = clause.Or(expr, clause.Eq{Column: col, Value: nil})
	}
	stmt.AddClause(clause.Where{Exprs: []clause.Expression{expr}})
}

func assignOnCreate(db *gorm.DB) {
	if db.Error != nil {
		return
	}
	stmt := db.Statement
	if stmt.Schema == nil {
		return
	}
	mode, ok := Tables[baseTable(stmt)]
	if !ok {
		return
	}
	field := stmt.Schema.LookUpField(column)
	if field == nil {
		_ = db.AddError(fmt.Errorf("tenancy: %s está registrada pero su entidad no tiene TenantID", stmt.Table))
		return
	}

	isPlatform := tenant.IsPlatform(stmt.Context)
	id, hasTenant := tenant.FromContext(stmt.Context)
	if !isPlatform && !hasTenant {
		_ = db.AddError(fmt.Errorf("%w: insert en %s", tenant.ErrMissingTenant, stmt.Table))
		return
	}

	assign := func(rv reflect.Value) {
		current := tenantValue(field, stmt, rv)
		switch {
		case current == uuid.Nil && hasTenant:
			setTenant(field, stmt, rv, id)
		case current == uuid.Nil && mode == Strict:
			_ = db.AddError(fmt.Errorf("tenancy: insert en %s sin tenant_id en scope de plataforma", stmt.Table))
		case current != uuid.Nil && hasTenant && current != id:
			_ = db.AddError(fmt.Errorf("tenancy: insert en %s con tenant_id ajeno al contexto", stmt.Table))
		}
	}

	switch stmt.ReflectValue.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < stmt.ReflectValue.Len(); i++ {
			assign(reflect.Indirect(stmt.ReflectValue.Index(i)))
		}
	case reflect.Struct:
		assign(stmt.ReflectValue)
	}
}

func tenantValue(field *schema.Field, stmt *gorm.Statement, rv reflect.Value) uuid.UUID {
	value, isZero := field.ValueOf(stmt.Context, rv)
	if isZero {
		return uuid.Nil
	}
	switch v := value.(type) {
	case uuid.UUID:
		return v
	case *uuid.UUID:
		if v != nil {
			return *v
		}
	}
	return uuid.Nil
}

func setTenant(field *schema.Field, stmt *gorm.Statement, rv reflect.Value, id uuid.UUID) {
	var value any = id
	if field.FieldType.Kind() == reflect.Ptr {
		value = &id
	}
	if err := field.Set(stmt.Context, rv, value); err != nil {
		_ = stmt.AddError(err)
	}
}

// baseTable devuelve el nombre real de la tabla aunque la consulta use un alias
// (Table("devices d")), que es como la usan la paginación y varios repositorios.
func baseTable(stmt *gorm.Statement) string {
	if stmt.TableExpr != nil && stmt.TableExpr.SQL != "" {
		fields := strings.Fields(stmt.TableExpr.SQL)
		if len(fields) > 0 {
			return strings.ReplaceAll(fields[0], `"`, "")
		}
	}
	if stmt.Table != "" {
		return stmt.Table
	}
	if stmt.Schema != nil {
		return stmt.Schema.Table
	}
	return ""
}
