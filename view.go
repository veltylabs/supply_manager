package supplymanager

import (
	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/view"
)

const (
	titleItems     = "Items"
	titleLocations = "Locations"
)

// NewItemView construye el Presenter de los artículos: el motor que envuelve un renderizador (crudview u otro).
//
// Ejemplo:
//
//	presenter := supplymanager.NewItemView(caller)
func NewItemView(caller router.Caller, opts ...view.Option) view.Presenter {
	b := view.NewCallerLister(caller,
		view.Ops{Module: ModelName, Page: view.Page{First: view.All}},
		func() model.TableSlice { return &SupplyItemList{} })
	allOpts := append([]view.Option{view.WithTitle(titleItems)}, opts...)
	return view.New(b, &SupplyItem{Unit: UnitPiece, IsActive: true}, allOpts...)
}

// NewLocationView construye el Presenter de las ubicaciones.
//
// Ejemplo:
//
//	presenter := supplymanager.NewLocationView(caller)
func NewLocationView(caller router.Caller, opts ...view.Option) view.Presenter {
	b := view.NewCallerLister(caller,
		view.Ops{Module: ModelName, Page: view.Page{First: view.All}},
		func() model.TableSlice { return &SupplyLocationList{} })
	allOpts := append([]view.Option{view.WithTitle(titleLocations)}, opts...)
	return view.New(b, &SupplyLocation{IsActive: true}, allOpts...)
}
