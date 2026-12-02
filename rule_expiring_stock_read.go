package supplymanager

import (
	"webtyp.com/crud"
	"webtyp.com/model"
)

// Read responde la lectura de expiring_stock usando within_days del filtro recibido.
func (p *ExpiringStock) Read(a crud.CurrentUser, filter *ExpiringStock, args crud.ReadArgs, m *Module) (model.ModelSlice, error) {
	var withinDays int64
	if filter != nil {
		withinDays = filter.WithinDays
	}
	rows, err := m.ListExpiring(ListExpiringArgs{TenantId: m.tenantID, WithinDays: withinDays})
	if err != nil {
		return nil, err
	}
	list := make(ExpiringStockList, len(rows))
	for i := range rows {
		row := rows[i]
		list[i] = &row
	}
	return &list, nil
}
