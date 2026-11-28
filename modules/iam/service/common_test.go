package service

import (
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/database/entities"
)

func TestScopeCovers(t *testing.T) {
	cases := []struct {
		have, want entities.IamScope
		covers     bool
	}{
		{entities.IamScopeTenant, entities.IamScopeOwn, true},
		{entities.IamScopeTenant, entities.IamScopeTenant, true},
		{entities.IamScopeGroup, entities.IamScopeTenant, false},
		{entities.IamScopeOwn, entities.IamScopeGroup, false},
		{"", entities.IamScopeOwn, false},
	}
	for _, tc := range cases {
		if got := scopeCovers(tc.have, tc.want); got != tc.covers {
			t.Errorf("scopeCovers(%q, %q) = %v, quiero %v", tc.have, tc.want, got, tc.covers)
		}
	}
}

func TestCanGrant(t *testing.T) {
	actor := grantMap{"web.fleet.vehicles.view": entities.IamScopeTenant, "web.fleet.vehicles.update": entities.IamScopeOwn}
	if !canGrant(true, nil, "cualquiera", entities.IamScopeTenant) {
		t.Error("la plataforma puede conceder todo")
	}
	if !canGrant(false, actor, "web.fleet.vehicles.view", entities.IamScopeOwn) {
		t.Error("un alcance mayor cubre uno menor")
	}
	if canGrant(false, actor, "web.fleet.vehicles.update", entities.IamScopeTenant) {
		t.Error("no se puede conceder más alcance del que se tiene")
	}
	if canGrant(false, actor, "web.fleet.vehicles.export", entities.IamScopeOwn) {
		t.Error("no se puede conceder un permiso que no se tiene")
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Supervisor de zona":   "supervisor-de-zona",
		"  Rol  con  espacios": "rol-con-espacios",
		"¡¡¡":                  codeFallback,
		"":                     codeFallback,
	}
	for input, want := range cases {
		if got := slugify(input); got != want {
			t.Errorf("slugify(%q) = %q, quiero %q", input, got, want)
		}
	}
	long := slugify("a-very-long-role-name-that-keeps-on-going-and-going-past-the-limit-of-fifty")
	if len(long) > maxCodeSize {
		t.Errorf("el código excede %d caracteres: %d", maxCodeSize, len(long))
	}
}

func TestInterfaceState(t *testing.T) {
	ix := &catalogIndex{
		clients:    map[string]entities.IamClient{"web": {Code: "web", Timestamp: entities.Timestamp{Status: true}}},
		modules:    map[string]entities.IamModule{"fleet": {Code: "fleet", Timestamp: entities.Timestamp{Status: true}}},
		interfaces: map[string]entities.IamInterface{"web.fleet.vehicles": {Code: "web.fleet.vehicles", ClientCode: "web", ModuleCode: "fleet", Timestamp: entities.Timestamp{Status: true}}},
	}
	access := &tenantAccess{clientsOff: map[string]bool{}, modulesOff: map[string]bool{}, interfacesOff: map[string]bool{}}

	if enabled, _ := ix.interfaceState(access, "web.fleet.vehicles"); !enabled {
		t.Error("sin nada apagado debe estar habilitada")
	}
	if enabled, _ := ix.interfaceState(nil, "web.fleet.vehicles"); !enabled {
		t.Error("sin tenant (plantillas) debe estar habilitada")
	}

	access.interfacesOff["web.fleet.vehicles"] = true
	if enabled, reason := ix.interfaceState(access, "web.fleet.vehicles"); enabled || reason != ReasonInterfaceDisabled {
		t.Errorf("interfaz apagada: enabled=%v reason=%q", enabled, reason)
	}
	access.interfacesOff = map[string]bool{}
	access.modulesOff["fleet"] = true
	if _, reason := ix.interfaceState(access, "web.fleet.vehicles"); reason != ReasonModuleDisabled {
		t.Errorf("módulo apagado: reason=%q", reason)
	}
	access.modulesOff = map[string]bool{}
	access.clientsOff["web"] = true
	if _, reason := ix.interfaceState(access, "web.fleet.vehicles"); reason != ReasonClientDisabled {
		t.Errorf("cliente apagado: reason=%q", reason)
	}
	if _, reason := ix.interfaceState(access, "web.desconocida"); reason != ReasonCatalogInactive {
		t.Errorf("interfaz inexistente: reason=%q", reason)
	}
}
