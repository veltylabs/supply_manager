package supplymanager

import (
	"slices"

	"webtyp.com/crud"
	"webtyp.com/model"
	"webtyp.com/storage"
)

// defaultMovementLimit es el número de movimientos que devuelve ListMovements cuando el llamador no especifica un límite.
const defaultMovementLimit = 100

// GetItem devuelve un artículo por su id.
//
// Ejemplo:
//
//	item, err := m.GetItem("t1", "1")
func (m *Module) GetItem(tenantId, id string) (SupplyItem, error) {
	if m.otherTenant(tenantId) {
		return SupplyItem{}, ErrItemNotFound
	}
	return getItem(m.store, id)
}

// GetLocation devuelve una ubicación por su id.
//
// Ejemplo:
//
//	loc, err := m.GetLocation("t1", "1")
func (m *Module) GetLocation(tenantId, id string) (SupplyLocation, error) {
	if m.otherTenant(tenantId) {
		return SupplyLocation{}, ErrLocationNotFound
	}
	return getLocation(m.store, id)
}

// GetBatch devuelve un lote del tenant.
//
// Ejemplo:
//
//	batch, err := m.GetBatch("t1", "1")
func (m *Module) GetBatch(tenantId, id string) (SupplyBatch, error) {
	if m.otherTenant(tenantId) {
		return SupplyBatch{}, ErrBatchNotFound
	}
	return getBatch(m.store, id)
}

// ListBatches devuelve los lotes de un artículo.
//
// Ejemplo:
//
//	batches, err := m.ListBatches("t1", "1")
func (m *Module) ListBatches(tenantId, itemId string) ([]SupplyBatch, error) {
	if m.otherTenant(tenantId) {
		return nil, nil
	}
	var out []SupplyBatch
	err := m.store.ReadAll(
		func() model.Model { return &SupplyBatch{} },
		crud.Query{Conditions: []storage.Condition{storage.Eq(SupplyBatch_.ItemId, itemId)}, Limit: crud.MaxPage},
		func(row model.Model) { out = append(out, *row.(*SupplyBatch)) },
	)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (m *Module) batchIDsOf(tenantId, itemId string) ([]string, error) {
	batches, err := m.ListBatches(tenantId, itemId)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(batches))
	for i, b := range batches {
		ids[i] = b.Id
	}
	return ids, nil
}

// ListStock devuelve los niveles de stock con cantidad > 0, opcionalmente de un artículo y/o una ubicación.
//
// Ejemplo:
//
//	stock, err := m.ListStock(ListStockArgs{TenantId: "t1", ItemId: "1"})
func (m *Module) ListStock(a ListStockArgs) ([]SupplyStockLevel, error) {
	if m.otherTenant(a.TenantId) {
		return nil, nil
	}
	var conds []storage.Condition
	if a.LocationId != "" {
		conds = append(conds, storage.Eq(SupplyStockLevel_.LocationId, a.LocationId))
	}
	var list []SupplyStockLevel
	err := m.store.ReadAll(
		func() model.Model { return &SupplyStockLevel{} },
		crud.Query{Conditions: conds, Limit: crud.MaxPage},
		func(row model.Model) { list = append(list, *row.(*SupplyStockLevel)) },
	)
	if err != nil {
		return nil, err
	}
	var batchIDs []string
	if a.ItemId != "" {
		if batchIDs, err = m.batchIDsOf(a.TenantId, a.ItemId); err != nil {
			return nil, err
		}
	}
	var out []SupplyStockLevel
	for _, l := range list {
		if l.Quantity <= 0 {
			continue
		}
		if a.ItemId != "" && !slices.Contains(batchIDs, l.BatchId) {
			continue
		}
		out = append(out, l)
	}
	return out, nil
}

// ListMovements devuelve el libro mayor desde el más reciente, opcionalmente filtrado por artículo, lote y rango de fechas.
//
// Ejemplo:
//
//	movs, err := m.ListMovements(ListMovementsArgs{TenantId: "t1", ItemId: "1", Limit: 10})
func (m *Module) ListMovements(a ListMovementsArgs) ([]SupplyMovement, error) {
	if m.otherTenant(a.TenantId) {
		return nil, nil
	}
	var conds []storage.Condition
	if a.BatchId != "" {
		conds = append(conds, storage.Eq(SupplyMovement_.BatchId, a.BatchId))
	}
	var list []SupplyMovement
	err := m.store.ReadAll(
		func() model.Model { return &SupplyMovement{} },
		crud.Query{Conditions: conds, Limit: crud.MaxPage},
		func(row model.Model) { list = append(list, *row.(*SupplyMovement)) },
	)
	if err != nil {
		return nil, err
	}
	var batchIDs []string
	if a.ItemId != "" {
		if batchIDs, err = m.batchIDsOf(a.TenantId, a.ItemId); err != nil {
			return nil, err
		}
	}
	var out []SupplyMovement
	for _, mv := range list {
		if a.ItemId != "" && !slices.Contains(batchIDs, mv.BatchId) {
			continue
		}
		if (a.From > 0 && mv.CreatedAt < a.From) || (a.To > 0 && mv.CreatedAt > a.To) {
			continue
		}
		out = append(out, mv)
	}
	slices.Reverse(out)
	slices.SortStableFunc(out, func(x, y SupplyMovement) int {
		switch {
		case x.CreatedAt > y.CreatedAt:
			return -1
		case x.CreatedAt < y.CreatedAt:
			return 1
		}
		return 0
	})
	limit := int(a.Limit)
	if limit <= 0 {
		limit = defaultMovementLimit
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ListItems devuelve los artículos del tenant del módulo, buscando por nombre y paginando con after/limit.
//
// Ejemplo:
//
//	items, err := m.ListItems("term", "", 50)
func (m *Module) ListItems(search, after string, limit int64) ([]SupplyItem, error) {
	var conds []storage.Condition
	if search != "" {
		conds = append(conds, storage.Like(SupplyItem_.Name, "%"+search+"%"))
	}
	if limit <= 0 {
		limit = crud.MaxPage
	}
	var out []SupplyItem
	err := m.store.ReadAll(
		func() model.Model { return &SupplyItem{} },
		crud.Query{Conditions: conds, After: after, Limit: limit},
		func(row model.Model) { out = append(out, *row.(*SupplyItem)) },
	)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListLocations devuelve las ubicaciones del tenant del módulo, buscando por nombre y paginando con after/limit.
//
// Ejemplo:
//
//	locs, err := m.ListLocations("term", "", 50)
func (m *Module) ListLocations(search, after string, limit int64) ([]SupplyLocation, error) {
	var conds []storage.Condition
	if search != "" {
		conds = append(conds, storage.Like(SupplyLocation_.Name, "%"+search+"%"))
	}
	if limit <= 0 {
		limit = crud.MaxPage
	}
	var out []SupplyLocation
	err := m.store.ReadAll(
		func() model.Model { return &SupplyLocation{} },
		crud.Query{Conditions: conds, After: after, Limit: limit},
		func(row model.Model) { out = append(out, *row.(*SupplyLocation)) },
	)
	if err != nil {
		return nil, err
	}
	return out, nil
}
