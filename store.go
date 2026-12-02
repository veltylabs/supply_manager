package supplymanager

import "webtyp.com/crud"

// StoreSupplyItem es el almacén aislado por tenant de los artículos.
func (m *Module) StoreSupplyItem() crud.Store { return m.store }

// StoreSupplyLocation es el almacén aislado por tenant de las ubicaciones.
func (m *Module) StoreSupplyLocation() crud.Store { return m.store }

// StoreSupplyBatch es el almacén aislado por tenant de los lotes.
func (m *Module) StoreSupplyBatch() crud.Store { return m.store }

// StoreSupplyStockLevel es el almacén aislado por tenant de los niveles de stock.
func (m *Module) StoreSupplyStockLevel() crud.Store { return m.store }

// StoreSupplyMovement es el almacén aislado por tenant de los movimientos.
func (m *Module) StoreSupplyMovement() crud.Store { return m.store }

// StoreSupplyOperation es el almacén aislado por tenant de las operaciones de stock.
func (m *Module) StoreSupplyOperation() crud.Store { return m.store }
