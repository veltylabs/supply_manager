//go:build wasm

package tests

import (
	"testing"

	"github.com/veltylabs/supply_manager/seed"
	"webtyp.com/crud"
	"webtyp.com/view"
)

func TestDemo_Valid(t *testing.T) {
	d, err := seed.Demo()
	if err != nil {
		t.Fatalf("seed.Demo(): %v", err)
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("Demo.Validate(): %v", err)
	}
	caller := view.NewRecords().Caller(crud.LoopbackActingAs(nil, d.ActingAs, d.Modules...))
	screens := d.Screens(view.BrowserDeps{Caller: caller})
	if len(screens) == 0 {
		t.Fatal("Demo.Screens returned 0 screens")
	}
}
