package ui

import (
	supplymanager "github.com/veltylabs/supply_manager"
	"webtyp.com/lang"
	"webtyp.com/model"
	"webtyp.com/view"
)

const (
	descSupply    lang.Text = "Stock levels, lot tracking, and storage location assignments"
	descItems     lang.Text = "Catalog of managed items, categories, and inventory configurations"
	descLocations lang.Text = "Storage facilities, rooms, and bin assignments"
)

// Screens declara las pantallas que este módulo ofrece al menú de la app.
func Screens(d view.BrowserDeps) []view.Screen {
	caller := d.Caller
	return []view.Screen{{
		ID:    ID,
		Label: Label,
		Icon:  string(IconSupply),
		Help:  descSupply,
		Children: []view.Screen{
			{
				ID:         ID + ".items",
				Label:      "Artículos",
				Icon:       string(IconItems),
				Permission: model.ResourceOf(&supplymanager.SupplyItemModel),
				Presenter:  supplymanager.NewItemView(caller, view.WithDescription(descItems)),
			},
			{
				ID:         ID + ".locations",
				Label:      "Ubicaciones",
				Icon:       string(IconLocations),
				Permission: model.ResourceOf(&supplymanager.SupplyLocationModel),
				Presenter:  supplymanager.NewLocationView(caller, view.WithDescription(descLocations)),
			},
		},
	}}
}
