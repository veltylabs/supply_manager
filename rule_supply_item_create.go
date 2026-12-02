package supplymanager

import (
	"webtyp.com/crud"
	"webtyp.com/time"
)

// Create es la regla de negocio de crear supply_item: valida la unidad y la unicidad de SKU en el tenant.
func (p *SupplyItem) Create(a crud.CurrentUser, tx crud.Tx, m *Module) (crud.RuleAnswer, error) {
	if err := checkItem(p); err != nil {
		return crud.RuleAnswer{}, err
	}
	if _, found, err := itemBySKU(tx, p.Sku); err != nil {
		return crud.RuleAnswer{}, err
	} else if found {
		return crud.RuleAnswer{}, ErrSkuExists
	}
	p.UpdatedAt = time.NowNano()
	return crud.ApplyAndPublish(), nil
}
