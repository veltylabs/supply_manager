//go:build browser

package tests

import (
	"testing"

	"github.com/veltylabs/supply_manager/ui"
	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/view"
)

// mockCaller es un router.Caller que registra la última operación invocada.
type mockCaller struct {
	lastOp router.Operation
	onCall func(op router.Operation, args model.Encodable, into model.Decodable) error
}

func (m *mockCaller) Call(op router.Operation, args model.Encodable, into model.Decodable, done func(err error)) {
	m.lastOp = op
	if m.onCall != nil {
		done(m.onCall(op, args, into))
		return
	}
	done(nil)
}

func (m *mockCaller) Dispatch(op router.Operation, args model.Encodable) { m.lastOp = op }

var _ router.Caller = (*mockCaller)(nil)

func TestUI_Screens(t *testing.T) {
	caller := view.NewRecords().Caller(&mockCaller{})
	screens := ui.Screens(view.BrowserDeps{Caller: caller})
	if len(screens) != 1 {
		t.Fatalf("len(screens) = %d, want 1", len(screens))
	}
	grp := screens[0]
	if err := grp.Validate(); err != nil {
		t.Fatalf("grp.Validate() error: %v", err)
	}
	if grp.ID != ui.ID {
		t.Errorf("grp.ID = %q, want %q", grp.ID, ui.ID)
	}
	if len(grp.Children) != 2 {
		t.Fatalf("len(grp.Children) = %d, want 2", len(grp.Children))
	}
	for _, child := range grp.Children {
		if err := child.Validate(); err != nil {
			t.Errorf("child %s Validate() error: %v", child.ID, err)
		}
		if child.Presenter.Description() == "" {
			t.Errorf("child %s Description() is empty", child.ID)
		}
	}
}
