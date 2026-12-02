package supplymanager

import (
	"webtyp.com/crud"
	"webtyp.com/model"
	"webtyp.com/storage"
)

// Delete es la regla de negocio de borrar supply_item: rechaza si el artículo ya tiene lotes en el historial.
func (p *SupplyItem) Delete(a crud.CurrentUser, tx crud.Tx, m *Module) (crud.RuleAnswer, error) {
	hasBatch := false
	err := tx.ReadAll(
		func() model.Model { return &SupplyBatch{} },
		crud.Query{Conditions: []storage.Condition{storage.Eq(SupplyBatch_.ItemId, p.Id)}, Limit: 1},
		func(_ model.Model) { hasBatch = true },
	)
	if err != nil {
		return crud.RuleAnswer{}, err
	}
	if hasBatch {
		return crud.RuleAnswer{}, ErrItemInUse
	}
	return crud.ApplyAndPublish(), nil
}
