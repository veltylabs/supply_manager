package supplymanager

import (
	"slices"

	"webtyp.com/crud"
	"webtyp.com/time"
)

// Update es la regla de negocio de actualizar supply_item: valida la unidad y la unicidad de SKU cuando cambian.
func (next *SupplyItem) Update(a crud.CurrentUser, tx crud.Tx, old *SupplyItem, fields []string, m *Module) (crud.RuleAnswer, error) {
	if slices.Contains(fields, SupplyItem_.Unit) {
		if err := checkItem(next); err != nil {
			return crud.RuleAnswer{}, err
		}
	}
	if slices.Contains(fields, SupplyItem_.Sku) && next.Sku != old.Sku {
		if _, found, err := itemBySKU(tx, next.Sku); err != nil {
			return crud.RuleAnswer{}, err
		} else if found {
			return crud.RuleAnswer{}, ErrSkuExists
		}
	}
	next.UpdatedAt = time.NowNano()
	return crud.ApplyAndPublish(), nil
}
