package supplymanager

import (
	"webtyp.com/crud"
	"webtyp.com/model"
	"webtyp.com/storage"
)

// Delete es la regla de negocio de borrar supply_location: rechaza si algún nivel de stock referencia la ubicación.
func (p *SupplyLocation) Delete(a crud.CurrentUser, tx crud.Tx, m *Module) (crud.RuleAnswer, error) {
	hasLevel := false
	err := tx.ReadAll(
		func() model.Model { return &SupplyStockLevel{} },
		crud.Query{Conditions: []storage.Condition{storage.Eq(SupplyStockLevel_.LocationId, p.Id)}, Limit: 1},
		func(_ model.Model) { hasLevel = true },
	)
	if err != nil {
		return crud.RuleAnswer{}, err
	}
	if hasLevel {
		return crud.RuleAnswer{}, ErrLocationInUse
	}
	return crud.ApplyAndPublish(), nil
}
