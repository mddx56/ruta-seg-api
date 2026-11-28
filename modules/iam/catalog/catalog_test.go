package catalog

import "testing"

func TestCatalogIsConsistent(t *testing.T) {
	file, err := Parse()
	if err != nil {
		t.Fatal(err)
	}

	clients := map[string]bool{}
	for _, client := range file.Clients {
		clients[client.Code] = true
	}
	modules := map[string]bool{}
	for _, module := range file.Modules {
		if modules[module.Code] {
			t.Errorf("módulo repetido: %s", module.Code)
		}
		modules[module.Code] = true
	}

	interfaces := map[string]bool{}
	links := map[string]string{}
	permissions := map[string]bool{}
	for _, entry := range file.Interfaces {
		if interfaces[entry.Code] {
			t.Errorf("interfaz repetida: %s", entry.Code)
		}
		interfaces[entry.Code] = true
		if !clients[entry.Client] {
			t.Errorf("%s: cliente desconocido %q", entry.Code, entry.Client)
		}
		if !modules[entry.Module] {
			t.Errorf("%s: módulo desconocido %q", entry.Code, entry.Module)
		}
		if want := entry.Client + "." + entry.Module + "."; len(entry.Code) <= len(want) || entry.Code[:len(want)] != want {
			t.Errorf("%s: el código debe empezar con %s", entry.Code, want)
		}
		key := entry.Client + "|" + entry.Link
		if other, exists := links[key]; exists {
			t.Errorf("%s y %s comparten el link %s en el cliente %s", entry.Code, other, entry.Link, entry.Client)
		}
		links[key] = entry.Code
		if len(entry.Actions) == 0 {
			t.Errorf("%s no declara acciones", entry.Code)
		}
		for _, action := range entry.Actions {
			if file.ActionLabels[action] == "" {
				t.Errorf("%s: la acción %q no tiene etiqueta", entry.Code, action)
			}
			code := permissionCode(entry.Code, action)
			if permissions[code] {
				t.Errorf("permiso repetido: %s", code)
			}
			permissions[code] = true
		}
	}

	for _, role := range file.SeedRoles {
		if role.Code == "" || role.Name == "" {
			t.Errorf("rol semilla incompleto: %+v", role)
		}
		for _, grant := range role.Grants {
			if grant.Scope != "own" && grant.Scope != "group" && grant.Scope != "tenant" {
				t.Errorf("%s: alcance inválido %q", role.Code, grant.Scope)
			}
			for _, pattern := range grant.Match {
				found := false
				for code := range permissions {
					if matches([]string{pattern}, code) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("%s: el patrón %q no coincide con ningún permiso", role.Code, pattern)
				}
			}
		}
	}
}

func TestMatches(t *testing.T) {
	cases := []struct {
		patterns []string
		code     string
		want     bool
	}{
		{[]string{"web.fleet.*"}, "web.fleet.vehicles.view", true},
		{[]string{"web.fleet.*"}, "web.fleetx.vehicles.view", false},
		{[]string{"web.users.list.view"}, "web.users.list.view", true},
		{[]string{"web.users.list.view"}, "web.users.list.viewer", false},
		{[]string{"mobile.*"}, "web.core.session.login", false},
	}
	for _, tc := range cases {
		if got := matches(tc.patterns, tc.code); got != tc.want {
			t.Errorf("matches(%v, %q) = %v, quiero %v", tc.patterns, tc.code, got, tc.want)
		}
	}
}
