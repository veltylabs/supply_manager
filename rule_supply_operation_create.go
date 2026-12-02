package supplymanager

import (
	"webtyp.com/crud"
	"webtyp.com/time"
)

// Create es la regla de negocio de crear supply_operation: ejecuta la acción de stock (receive, entry, output, transfer)
// dentro de la transacción y guarda los ids de movimientos resultantes en movement_ids.
func (p *SupplyOperation) Create(a crud.CurrentUser, tx crud.Tx, m *Module) (crud.RuleAnswer, error) {
	p.ActorId = a.UserID
	if _, _, err := m.runOperation(tx, p, time.NowNano()); err != nil {
		return crud.RuleAnswer{}, err
	}
	return crud.ApplyAndPublish(), nil
}
