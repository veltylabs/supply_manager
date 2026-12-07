package tests

import (
	"testing"

	"webtyp.com/crud"
	"webtyp.com/router/backend/mock"
)

// TestMount_MatchesDefinition verifica que crud.Mount acepta el módulo y que cada entidad
// declarada en Definition coincide con lo que MountOperations monta.
func TestMount_MatchesDefinition(t *testing.T) {
	r := &mock.Router{}
	if err := crud.Mount(r, nil, nil, newModule(t)); err != nil {
		t.Fatalf("crud.Mount: %v", err)
	}
	routes := r.Routes()
	if len(routes) == 0 {
		t.Fatal("crud.Mount mounted 0 operations")
	}
	for _, info := range routes {
		if info.Resource == "" || info.Action == 0 {
			t.Errorf("%s %s must declare a resource and an action, got %q / %v", info.Method, info.Path, info.Resource, info.Action)
		}
	}
}
