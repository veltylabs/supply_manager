package supplymanager

import (
	"webtyp.com/crud"
	"webtyp.com/model"
)

// Read responde la lectura de low_stock con los artículos activos cuyo total está en o por debajo de su mínimo.
func (p *LowStock) Read(a crud.CurrentUser, filter *LowStock, args crud.ReadArgs, m *Module) (model.ModelSlice, error) {
	rows, err := m.ListLowStock(ListLowStockArgs{TenantId: m.tenantID})
	if err != nil {
		return nil, err
	}
	list := make(LowStockList, len(rows))
	for i := range rows {
		row := rows[i]
		list[i] = &row
	}
	return &list, nil
}
