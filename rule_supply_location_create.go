package supplymanager

import (
	"webtyp.com/crud"
	"webtyp.com/time"
)

// Create es la regla de negocio de crear supply_location: valida nombre único y a lo sumo una ubicación activa por sala.
func (p *SupplyLocation) Create(a crud.CurrentUser, tx crud.Tx, m *Module) (crud.RuleAnswer, error) {
	if _, found, err := locationByName(tx, p.Name); err != nil {
		return crud.RuleAnswer{}, err
	} else if found {
		return crud.RuleAnswer{}, ErrLocationNameExists
	}
	if err := checkRoomFree(tx, p); err != nil {
		return crud.RuleAnswer{}, err
	}
	p.UpdatedAt = time.NowNano()
	return crud.ApplyAndPublish(), nil
}
