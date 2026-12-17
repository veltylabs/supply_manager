package seed

import (
	supplymanager "github.com/veltylabs/supply_manager"
	"github.com/veltylabs/supply_manager/migrate"
	"github.com/veltylabs/supply_manager/ui"
	"webtyp.com/crud"
	"webtyp.com/ddl"
	"webtyp.com/events/inprocess"
	"webtyp.com/orm"
	"webtyp.com/storage/mem"
	"webtyp.com/unixid"
	"webtyp.com/view"
)

// Demo crea una demostración ejecutable de supply_manager sobre mem db con datos semilla.
func Demo() (view.Demo, error) {
	db := orm.New(mem.New())
	ids, err := unixid.NewUnixID()
	if err != nil {
		return view.Demo{}, err
	}
	const tenantID = "demo-tenant"
	mod, err := supplymanager.New(db, supplymanager.Deps{
		TenantID:  tenantID,
		IDs:       ids,
		Publisher: &inprocess.Broker{},
	})
	if err != nil {
		return view.Demo{}, err
	}
	if _, err := Load(mod, tenantID); err != nil {
		return view.Demo{}, err
	}
	return view.Demo{
		Label:    ui.Label,
		Timezone: "America/Santiago",
		Cases:    []view.DemoCase{{ActingAs: "u1"}},
		Modules:  []crud.Module{mod},
		Migrations: []ddl.Step{
			{Name: supplymanager.ModelName, Run: migrate.Migrate},
		},
		Screens: func(d view.BrowserDeps) []view.Screen {
			return ui.Screens(d)
		},
	}, nil
}
