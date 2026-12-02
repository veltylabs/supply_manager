package supplymanager

import (
	"webtyp.com/crud"
	"webtyp.com/model"
	"webtyp.com/time"
)

var importItemCols = []string{
	SupplyItem_.Sku,
	SupplyItem_.Name,
	SupplyItem_.Unit,
	SupplyItem_.MinQuantity,
	SupplyItem_.IsActive,
	SupplyItem_.UpdatedAt,
}

var importLocationCols = []string{
	SupplyLocation_.Name,
	SupplyLocation_.RoomId,
	SupplyLocation_.IsActive,
	SupplyLocation_.UpdatedAt,
}

// ImportItem guarda un artículo para cargas semilla o migraciones: lo crea o actualiza si ya existe ese id,
// validando las mismas reglas de dominio que la creación por crud sin publicar eventos.
//
// Ejemplo:
//
//	item, err := m.ImportItem(SupplyItem{Sku: "GUANTES", Name: "Guantes", Unit: UnitPair, IsActive: true})
func (m *Module) ImportItem(p SupplyItem) (SupplyItem, error) {
	if p.Id == "" {
		p.Id = m.ids.NewID()
	}
	p.TenantId = m.tenantID
	p.UpdatedAt = time.NowNano()
	if err := checkItem(&p); err != nil {
		return SupplyItem{}, err
	}
	if err := model.ValidateFields(model.ActionCreate, &p); err != nil {
		return SupplyItem{}, err
	}
	err := m.store.Atomic(func(tx crud.Tx) error {
		if other, found, err := itemBySKU(tx, p.Sku); err != nil {
			return err
		} else if found && other.Id != p.Id {
			return ErrSkuExists
		}
		var existing SupplyItem
		err := tx.ReadOne(&existing, p.Id)
		if err == nil {
			return tx.UpdateFields(&p, p.Id, importItemCols)
		}
		if model.KindOf(err) == model.ErrorNotFound {
			return tx.Create(&p)
		}
		return err
	})
	if err != nil {
		return SupplyItem{}, err
	}
	return p, nil
}

// ImportLocation guarda una ubicación para cargas semilla o migraciones: la crea o actualiza si ya existe ese id,
// validando las mismas reglas de dominio que la creación por crud sin publicar eventos.
//
// Ejemplo:
//
//	loc, err := m.ImportLocation(SupplyLocation{Name: "Bodega", IsActive: true})
func (m *Module) ImportLocation(l SupplyLocation) (SupplyLocation, error) {
	if l.Id == "" {
		l.Id = m.ids.NewID()
	}
	l.TenantId = m.tenantID
	l.UpdatedAt = time.NowNano()
	if err := model.ValidateFields(model.ActionCreate, &l); err != nil {
		return SupplyLocation{}, err
	}
	err := m.store.Atomic(func(tx crud.Tx) error {
		if other, found, err := locationByName(tx, l.Name); err != nil {
			return err
		} else if found && other.Id != l.Id {
			return ErrLocationNameExists
		}
		if err := checkRoomFree(tx, &l); err != nil {
			return err
		}
		var existing SupplyLocation
		err := tx.ReadOne(&existing, l.Id)
		if err == nil {
			return tx.UpdateFields(&l, l.Id, importLocationCols)
		}
		if model.KindOf(err) == model.ErrorNotFound {
			return tx.Create(&l)
		}
		return err
	})
	if err != nil {
		return SupplyLocation{}, err
	}
	return l, nil
}
