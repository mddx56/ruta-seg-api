package authz

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"

	"github.com/Caknoooo/go-gin-clean-starter/modules/iam/catalog"
)

func TestPermissionConstantsExistInCatalog(t *testing.T) {
	file, err := catalog.Parse()
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, entry := range file.Interfaces {
		for _, action := range entry.Actions {
			known[entry.Code+"."+action] = true
		}
	}

	parsed, err := parser.ParseFile(token.NewFileSet(), "permissions.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	ast.Inspect(parsed, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for _, value := range spec.Values {
			literal, ok := value.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				continue
			}
			code, _ := strconv.Unquote(literal.Value)
			checked++
			if !known[code] {
				t.Errorf("el permiso %q no existe en catalog.json", code)
			}
		}
		return true
	})
	if checked == 0 {
		t.Fatal("no se encontró ningún permiso en permissions.go")
	}
}

func TestEffectiveAllows(t *testing.T) {
	grants := map[Permission]string{
		WebDevicesExport:              "tenant",
		"web.devices.list.view":       "tenant",
		WebUsersBlock:                 "tenant",
		WebInstallationsQuickCreate:   "own",
		"web.installations.list.view": "own",
	}
	cases := []struct {
		name       string
		effective  Effective
		permission Permission
		wantScope  string
		want       bool
	}{
		{"con view y acción", Effective{Active: true, Grants: grants}, WebDevicesExport, "tenant", true},
		{"acción sin view de su interfaz", Effective{Active: true, Grants: grants}, WebUsersBlock, "", false},
		{"alcance del permiso", Effective{Active: true, Grants: grants}, WebInstallationsQuickCreate, "own", true},
		{"no concedido", Effective{Active: true, Grants: grants}, WebDevicesImport, "", false},
		{"acceso total", Effective{Active: true, All: true}, WebBackupRun, "tenant", true},
		{"login sin view en su interfaz", Effective{Active: true, Grants: map[Permission]string{"web.core.session.login": "tenant"}, Standalone: map[Permission]bool{"web.core.session.login": true}}, "web.core.session.login", "tenant", true},
		{"inactivo no pasa ni con acceso total", Effective{All: true}, WebBackupRun, "", false},
	}
	for _, tc := range cases {
		scope, ok := tc.effective.Allows(tc.permission)
		if ok != tc.want || scope != tc.wantScope {
			t.Errorf("%s: Allows(%s) = (%q, %v), quiero (%q, %v)", tc.name, tc.permission, scope, ok, tc.wantScope, tc.want)
		}
	}
}
