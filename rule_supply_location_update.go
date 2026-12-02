package supplymanager

import (
	"slices"

	"webtyp.com/crud"
	"webtyp.com/time"
)

// Update es la regla de negocio de actualizar supply_location: valida nombre único y unicidad activa de sala.
func (next *SupplyLocation) Update(a crud.CurrentUser, tx crud.Tx, old *SupplyLocation, fields []string, m *Module) (crud.RuleAnswer, error) {
	merged := *old
	if slices.Contains(fields, SupplyLocation_.Name) {
		merged.Name = next.Name
	}
	if slices.Contains(fields, SupplyLocation_.RoomId) {
		merged.RoomId = next.RoomId
	}
	if slices.Contains(fields, SupplyLocation_.IsActive) {
		merged.IsActive = next.IsActive
	}
	if merged.Name != old.Name {
		if _, found, err := locationByName(tx, merged.Name); err != nil {
			return crud.RuleAnswer{}, err
		} else if found {
			return crud.RuleAnswer{}, ErrLocationNameExists
		}
	}
	if err := checkRoomFree(tx, &merged); err != nil {
		return crud.RuleAnswer{}, err
	}
	next.UpdatedAt = time.NowNano()
	return crud.ApplyAndPublish(), nil
}
