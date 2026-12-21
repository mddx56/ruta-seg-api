package authz

// Códigos de permiso (cliente.módulo.interfaz.acción). Deben existir en modules/iam/catalog/catalog.json:
// permissions_test.go lo verifica.
const (
	WebUsersView          Permission = "web.users.list.view"
	WebUsersStatus        Permission = "web.users.list.status"
	WebUsersBlock         Permission = "web.users.list.block"
	WebUsersResetPassword Permission = "web.users.list.reset-password"
	WebUsersAssignRole    Permission = "web.users.list.assign-role"

	WebDevicesStatus Permission = "web.devices.list.status"
	WebDevicesExport Permission = "web.devices.list.export"
	WebDevicesImport Permission = "web.devices.list.import"

	WebInstallationsView        Permission = "web.installations.list.view"
	WebInstallationsCreate      Permission = "web.installations.list.create"
	WebInstallationsQuickCreate Permission = "web.installations.list.quick-create"
	WebInstallationsUninstall   Permission = "web.installations.list.uninstall"

	WebMakesCreate Permission = "web.fleet.makes.create"
	WebMakesUpdate Permission = "web.fleet.makes.update"
	WebMakesStatus Permission = "web.fleet.makes.status"

	WebModelsCreate Permission = "web.fleet.models.create"
	WebModelsUpdate Permission = "web.fleet.models.update"
	WebModelsStatus Permission = "web.fleet.models.status"

	WebVehicleTypesCreate Permission = "web.fleet.vehicle-types.create"
	WebVehicleTypesUpdate Permission = "web.fleet.vehicle-types.update"
	WebVehicleTypesStatus Permission = "web.fleet.vehicle-types.status"

	WebAlarmTypesCreate Permission = "web.alarms.types.create"

	WebDashboardView Permission = "web.dashboard.overview.view"

	WebPositionsViewDetails Permission = "web.monitoring.positions.view-details"

	WebRolesView   Permission = "web.iam.roles.view"
	WebRolesManage Permission = "web.iam.roles.manage"
	WebAuditView   Permission = "web.iam.audit.view"
	WebSimulator   Permission = "web.iam.simulator.view"

	WebTenantsView           Permission = "web.platform.tenants.view"
	WebTenantsCreate         Permission = "web.platform.tenants.create"
	WebTenantsUpdate         Permission = "web.platform.tenants.update"
	WebTenantsStatus         Permission = "web.platform.tenants.status"
	WebTenantsManageAccess   Permission = "web.platform.tenants.manage-access"
	WebTenantsTransferDevice Permission = "web.platform.tenants.transfer-device"

	WebTemplatesView   Permission = "web.platform.templates.view"
	WebTemplatesManage Permission = "web.platform.templates.manage"

	WebCatalogView   Permission = "web.platform.catalog.view"
	WebCatalogManage Permission = "web.platform.catalog.manage"

	WebPlatformAuditView Permission = "web.platform.audit.view"

	WebAppVersionsCreate Permission = "web.platform.app-versions.create"
	WebAppVersionsUpdate Permission = "web.platform.app-versions.update"
	WebAppVersionsStatus Permission = "web.platform.app-versions.status"

	WebBackupRun Permission = "web.platform.backup.run"
)
