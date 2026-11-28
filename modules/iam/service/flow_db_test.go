package service

import (
	"context"
	"os"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/dto"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const dsnEnv = "IAM_TEST_DSN"

type flow struct {
	t         *testing.T
	ctx       context.Context
	roles     *roleService
	userRoles *userRoleService
	actor     dto.Actor
	platform  dto.Actor
	otherUser uuid.UUID
}

// newFlow abre una transacción sobre la base indicada y la revierte al terminar: no deja datos.
func newFlow(t *testing.T) *flow {
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skipf("define %s para correr las pruebas contra la base local", dsnEnv)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })

	var tenant entities.Tenant
	if err := tx.First(&tenant).Error; err != nil {
		t.Fatal(err)
	}
	var admin entities.IamRole
	if err := tx.Where("tenant_id = ? AND code = 'admin'", tenant.ID).First(&admin).Error; err != nil {
		t.Fatalf("falta el rol admin: corre --iam:seed (%v)", err)
	}

	type userRef struct{ ID uuid.UUID }
	var adminUser, other userRef
	tx.Table("users").Select("id").Where("tenant_id = ? AND role_id = ?", tenant.ID, admin.ID).Limit(1).Scan(&adminUser)
	tx.Table("users").Select("id").Where("tenant_id = ? AND (role_id IS NULL OR role_id <> ?)", tenant.ID, admin.ID).Limit(1).Scan(&other)
	if adminUser.ID == uuid.Nil || other.ID == uuid.Nil {
		t.Skip("se necesita un usuario administrador y otro que no lo sea en la base")
	}

	f := &flow{t: t, ctx: context.Background(), otherUser: other.ID}
	f.roles = &roleService{base{db: tx}}
	f.userRoles = &userRoleService{base{db: tx}}
	f.actor = dto.Actor{UserID: adminUser.ID, TenantID: tenant.ID}
	f.platform = dto.Actor{UserID: adminUser.ID, TenantID: tenant.ID, IsPlatform: true}
	return f
}

func (f *flow) expect(apiErr *dto.Error, code string) {
	f.t.Helper()
	if apiErr == nil {
		f.t.Fatalf("se esperaba el error %s y no hubo error", code)
	}
	if apiErr.Code != code {
		f.t.Fatalf("se esperaba %s y llegó %s (%s)", code, apiErr.Code, apiErr.Message)
	}
}

func (f *flow) must(apiErr *dto.Error) {
	f.t.Helper()
	if apiErr != nil {
		f.t.Fatalf("error inesperado %s: %s", apiErr.Code, apiErr.Message)
	}
}

func grants(pairs ...string) []dto.GrantInput {
	result := []dto.GrantInput{}
	for i := 0; i < len(pairs); i += 2 {
		result = append(result, dto.GrantInput{Permission: pairs[i], Scope: entities.IamScope(pairs[i+1])})
	}
	return result
}

func TestRoleLifecycleDB(t *testing.T) {
	f := newFlow(t)

	list, apiErr := f.roles.List(f.ctx, f.actor, false, dto.RoleFilter{})
	f.must(apiErr)
	if len(list) < 2 {
		t.Fatalf("se esperaban al menos 2 roles semilla y hay %d", len(list))
	}

	created, apiErr := f.roles.Create(f.ctx, f.actor, false, dto.RoleCreateRequest{Name: "Rol de prueba"})
	f.must(apiErr)
	again, apiErr := f.roles.Create(f.ctx, f.actor, false, dto.RoleCreateRequest{Name: "Rol de prueba"})
	f.must(apiErr)
	if created.Code == again.Code {
		t.Fatalf("el código debe ser único por tenant: %s", created.Code)
	}

	_, apiErr = f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, dto.PermissionsRequest{Grants: grants("web.fleet.vehicles.create", "tenant")})
	f.expect(apiErr, dto.CodeViewRequired)

	_, apiErr = f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, dto.PermissionsRequest{Grants: grants("web.settings.general.view", "tenant")})
	f.expect(apiErr, dto.CodePrivilegeEscalation)

	_, apiErr = f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, dto.PermissionsRequest{Grants: grants("web.platform.tenants.view", "tenant")})
	f.expect(apiErr, dto.CodeProtectedPermission)

	_, apiErr = f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, dto.PermissionsRequest{Grants: grants("web.sales.plans.view", "tenant")})
	f.expect(apiErr, dto.CodeModuleDisabled)

	_, apiErr = f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, dto.PermissionsRequest{Grants: grants("web.fleet.vehicles.view", "alcance-raro")})
	f.expect(apiErr, dto.CodeInvalidScope)

	_, apiErr = f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, dto.PermissionsRequest{Grants: grants("web.no.existe.view", "own")})
	f.expect(apiErr, dto.CodeUnknownPermission)

	request := dto.PermissionsRequest{Grants: grants("web.fleet.vehicles.view", "tenant", "web.fleet.vehicles.create", "tenant")}
	preview, apiErr := f.roles.PreviewPermissions(f.ctx, f.actor, created.ID, request)
	f.must(apiErr)
	if len(preview.Added) != 2 {
		t.Fatalf("la vista previa debe agregar 2 permisos: %+v", preview)
	}
	detail, apiErr := f.roles.Get(f.ctx, f.actor, created.ID)
	f.must(apiErr)
	if len(detail.Grants) != 0 {
		t.Fatal("la vista previa no debe escribir")
	}

	request.ExpectedVersion = "2000-01-01T00:00:00Z"
	_, apiErr = f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, request)
	f.expect(apiErr, dto.CodeRoleModified)

	request.ExpectedVersion = detail.Version
	applied, apiErr := f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, request)
	f.must(apiErr)
	if len(applied.Added) != 2 || applied.Version == detail.Version {
		t.Fatalf("resultado inesperado: %+v", applied)
	}

	downgrade := dto.PermissionsRequest{Grants: grants("web.fleet.vehicles.view", "own")}
	diff, apiErr := f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, downgrade)
	f.must(apiErr)
	if len(diff.Removed) != 1 || len(diff.ChangedScope) != 1 {
		t.Fatalf("debe quitar 1 y cambiar el alcance de 1: %+v", diff)
	}

	copied, apiErr := f.roles.Copy(f.ctx, f.actor, created.ID, dto.RoleCopyRequest{Name: "Copia de prueba"})
	f.must(apiErr)
	if copied.Role.Permissions != 1 || len(copied.Skipped) != 0 {
		t.Fatalf("la copia debe traer 1 permiso: %+v", copied)
	}

	f.must(f.roles.SetDefault(f.ctx, f.actor, copied.Role.ID))
	f.expect(f.roles.Delete(f.ctx, f.actor, copied.Role.ID, nil), dto.CodeDefaultRoleRequired)
	var original dto.RoleSummary
	for _, role := range list {
		if role.IsDefault {
			original = role
		}
	}
	if original.ID != uuid.Nil {
		f.must(f.roles.SetDefault(f.ctx, f.actor, original.ID))
	}

	inactive := false
	_, apiErr = f.roles.Update(f.ctx, f.actor, created.ID, dto.RoleUpdateRequest{Status: &inactive})
	f.must(apiErr)
	f.expect(f.userRoles.ChangeRole(f.ctx, f.actor, f.otherUser, created.ID), dto.CodeInactiveRole)
	active := true
	_, apiErr = f.roles.Update(f.ctx, f.actor, created.ID, dto.RoleUpdateRequest{Status: &active})
	f.must(apiErr)

	f.expect(f.userRoles.ChangeRole(f.ctx, f.actor, f.actor.UserID, created.ID), dto.CodeSelfModification)
	f.must(f.userRoles.ChangeRole(f.ctx, f.actor, f.otherUser, created.ID))

	preview2, apiErr := f.userRoles.Preview(f.ctx, f.actor, f.otherUser, copied.Role.ID)
	f.must(apiErr)
	if preview2.ToRole != "Copia de prueba" {
		t.Fatalf("la vista previa del usuario debe apuntar al rol destino: %+v", preview2)
	}

	f.expect(f.roles.Delete(f.ctx, f.actor, created.ID, nil), dto.CodeRoleInUse)
	f.must(f.roles.Delete(f.ctx, f.actor, created.ID, &copied.Role.ID))
	users, apiErr := f.roles.Users(f.ctx, f.actor, copied.Role.ID)
	f.must(apiErr)
	if len(users) != 1 {
		t.Fatalf("el usuario debe haber pasado al rol de destino: %+v", users)
	}
}

func TestProtectedRolesDB(t *testing.T) {
	f := newFlow(t)

	var platformRole entities.IamRole
	if err := f.roles.db.Where("is_platform = true").First(&platformRole).Error; err != nil {
		t.Skip("no hay rol de plataforma")
	}
	_, apiErr := f.roles.Get(f.ctx, f.platform, platformRole.ID)
	f.expect(apiErr, dto.CodeProtectedRole)
	f.expect(f.userRoles.ChangeRole(f.ctx, f.actor, f.otherUser, platformRole.ID), dto.CodeNotFound)

	_, apiErr = f.roles.Create(f.ctx, f.actor, true, dto.RoleCreateRequest{Name: "Plantilla"})
	f.expect(apiErr, dto.CodeProtectedRole)

	template, apiErr := f.roles.Create(f.ctx, f.platform, true, dto.RoleCreateRequest{Name: "Plantilla de prueba"})
	f.must(apiErr)
	_, apiErr = f.roles.Get(f.ctx, f.actor, template.ID)
	f.expect(apiErr, dto.CodeNotFound)
	f.expect(f.userRoles.ChangeRole(f.ctx, f.platform, f.otherUser, template.ID), dto.CodeNotFound)

	copied, apiErr := f.roles.Copy(f.ctx, f.actor, template.ID, dto.RoleCopyRequest{Name: "Desde plantilla"})
	f.must(apiErr)
	if copied.Role.IsTemplate {
		t.Fatal("la copia de una plantilla es un rol normal del tenant")
	}
}

func TestAccessCatalogSimulatorAuditDB(t *testing.T) {
	f := newFlow(t)
	db := f.roles.db
	access := &tenantAccessService{base{db: db}}
	catalogSvc := &catalogService{base{db: db}}
	simulator := &simulatorService{base{db: db}}
	audit := &auditService{base{db: db}}

	var adminRole entities.IamRole
	if err := db.Where("tenant_id = ? AND code = 'admin'", f.actor.TenantID).First(&adminRole).Error; err != nil {
		t.Fatal(err)
	}

	result, apiErr := access.Update(f.ctx, f.platform, f.actor.TenantID, dto.TenantAccessUpdate{
		Modules: map[string]bool{"fleet": false}, Clients: map[string]bool{"mobile": false},
	})
	f.must(apiErr)
	if result.Impact.DisabledInterfaces == 0 || result.Impact.AffectedRoles == 0 {
		t.Fatalf("apagar flota debe afectar interfaces y roles: %+v %+v", result.Impact, result.Access.Modules)
	}
	for _, module := range result.Access.Modules {
		if module.Code == "fleet" && module.Enabled {
			t.Fatal("el módulo flota debe quedar apagado")
		}
	}

	tree, apiErr := catalogSvc.Tree(f.ctx, f.actor, "", false)
	f.must(apiErr)
	foundFleet := false
	for _, module := range tree.Modules {
		if module.Code == "fleet" {
			foundFleet = true
			for _, iface := range module.Interfaces {
				want := ReasonModuleDisabled
				if iface.Client == "mobile" {
					want = ReasonClientDisabled
				}
				if iface.Enabled || iface.DisabledReason != want {
					t.Fatalf("la interfaz %s debe verse apagada por módulo: %+v", iface.Code, iface)
				}
			}
		}
		if module.Kind == string(entities.IamModuleKindPlatform) {
			t.Fatal("el editor de un tenant no debe mostrar módulos de plataforma")
		}
	}
	if !foundFleet {
		t.Fatal("el módulo flota debe seguir apareciendo, deshabilitado")
	}

	_, apiErr = f.roles.ReplacePermissions(f.ctx, f.actor, adminRole.ID, dto.PermissionsRequest{Grants: grants("web.fleet.vehicles.view", "tenant")})
	if apiErr == nil {
		t.Fatal("no debe poder editarse el propio rol")
	}
	created, apiErr := f.roles.Create(f.ctx, f.actor, false, dto.RoleCreateRequest{Name: "Con flota"})
	f.must(apiErr)
	_, apiErr = f.roles.ReplacePermissions(f.ctx, f.actor, created.ID, dto.PermissionsRequest{Grants: grants("web.fleet.vehicles.view", "tenant")})
	f.expect(apiErr, dto.CodeModuleDisabled)

	roleID := adminRole.ID
	simulated, apiErr := simulator.Simulate(f.ctx, f.actor, nil, &roleID, "web")
	f.must(apiErr)
	reasons := map[string]string{}
	for _, permission := range simulated.Permissions {
		reasons[permission.Permission] = permission.Reason
	}
	if reasons["web.fleet.vehicles.view"] != ReasonModuleDisabled || reasons["web.platform.tenants.view"] != ReasonPlatformOnly {
		t.Fatalf("razones inesperadas: %q / %q", reasons["web.fleet.vehicles.view"], reasons["web.platform.tenants.view"])
	}

	_, apiErr = simulator.Simulate(f.ctx, f.actor, nil, nil, "web")
	f.expect(apiErr, dto.CodeInvalidRequest)

	taken := "/vehicles"
	f.expect(catalogSvc.UpdateInterface(f.ctx, f.platform, "web.fleet.models", dto.CatalogInterfaceUpdate{Link: &taken}), dto.CodeLinkTaken)
	label := "Modelos de prueba"
	f.must(catalogSvc.UpdateInterface(f.ctx, f.platform, "web.fleet.models", dto.CatalogInterfaceUpdate{Label: &label}))

	synced, apiErr := catalogSvc.Sync(f.ctx, f.platform)
	f.must(apiErr)
	if synced.CreatedInterfaces != 0 || synced.CreatedPermissions != 0 {
		t.Fatalf("sincronizar de nuevo no debe crear nada: %+v", synced)
	}

	page, err := audit.List(f.ctx, dto.AuditFilter{TenantID: &f.actor.TenantID})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total == 0 || page.Items[0].Summary == "" {
		t.Fatalf("la auditoría debe tener entradas con resumen: %+v", page)
	}

	same, apiErr := access.Copy(f.ctx, f.platform, f.actor.TenantID, dto.TenantAccessCopyRequest{FromTenantID: f.actor.TenantID})
	f.must(apiErr)
	if same.Impact.DisabledInterfaces != 0 {
		t.Fatalf("copiar el acceso de sí mismo no cambia nada: %+v", same.Impact)
	}
}

func TestCatalogCreateDB(t *testing.T) {
	f := newFlow(t)
	catalogSvc := &catalogService{base{db: f.roles.db}}

	f.must(catalogSvc.CreateModule(f.ctx, f.platform, dto.CatalogModuleCreate{Code: "reportes", Label: "Reportes"}))
	f.expect(catalogSvc.CreateModule(f.ctx, f.platform, dto.CatalogModuleCreate{Code: "reportes", Label: "Otra vez"}), dto.CodeCodeTaken)
	f.expect(catalogSvc.CreateModule(f.ctx, f.platform, dto.CatalogModuleCreate{Code: "Mal Código", Label: "x"}), dto.CodeInvalidRequest)

	req := dto.CatalogInterfaceCreate{
		Client: "web", Module: "reportes", Slug: "ventas", Label: "Ventas", Link: "/reportes/ventas",
		Actions: []dto.CatalogActionInput{{Action: "view", Label: "Ver"}, {Action: "export", Label: "Exportar"}},
	}
	f.must(catalogSvc.CreateInterface(f.ctx, f.platform, req))
	f.expect(catalogSvc.CreateInterface(f.ctx, f.platform, req), dto.CodeCodeTaken)
	req.Slug = "otra"
	f.expect(catalogSvc.CreateInterface(f.ctx, f.platform, req), dto.CodeLinkTaken)

	f.must(catalogSvc.AddAction(f.ctx, f.platform, "web.reportes.ventas", dto.CatalogActionInput{Action: "print", Label: "Imprimir"}))
	f.expect(catalogSvc.AddAction(f.ctx, f.platform, "web.reportes.ventas", dto.CatalogActionInput{Action: "print", Label: "Imprimir"}), dto.CodeCodeTaken)
	f.must(catalogSvc.RemoveAction(f.ctx, f.platform, "web.reportes.ventas", "print"))
	f.expect(catalogSvc.RemoveAction(f.ctx, f.platform, "web.reportes.ventas", "print"), dto.CodeNotFound)

	synced, apiErr := catalogSvc.Sync(f.ctx, f.platform)
	f.must(apiErr)
	if synced.Deprecated != 0 || synced.Reactivated != 0 {
		t.Fatalf("sincronizar no debe tocar lo creado desde la UI: %+v", synced)
	}
	var active int64
	f.roles.db.Table("iam.permissions").Where("interface_code = ? AND deprecated_at IS NULL", "web.reportes.ventas").Count(&active)
	if active != 2 {
		t.Fatalf("la pantalla debe conservar sus 2 acciones activas, tiene %d", active)
	}
}
