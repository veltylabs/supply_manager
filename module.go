package supplymanager

import (
	"webtyp.com/crud"
	"webtyp.com/events"
	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/money"
	"webtyp.com/notify"
	"webtyp.com/orm"
	"webtyp.com/stock"
	"webtyp.com/storage"
	"webtyp.com/time"
)

// TopicMovementRegistered se publica una vez por cada movimiento de stock, después del commit. Payload: *SupplyMovement.
const TopicMovementRegistered = "supply.movement.registered"

const (
	// sourceType es el Ref.Type de los hechos de costo: el movimiento es su causa.
	sourceType = "supply_movement"

	msgNeedIDs      = "supply: Deps.IDs is required"
	msgPublishCost  = "supply: the stock change was saved but its cost fact could not be published:"
	msgBelowMinimum = "%v %s left; minimum %v."
)

// Deps son las dependencias que el módulo necesita de la aplicación que lo compone.
type Deps struct {
	TenantID   string            // requerido: el tenant al que pertenece este módulo
	IDs        model.IDGenerator // requerido: el módulo nunca construye un generador
	Publisher  events.Publisher  // opcional: nil desactiva los eventos y los hechos de costo
	MoneyScope string            // opcional: el área del negocio a la que pertenecen los hechos de costo; "" desactiva los hechos de costo
	AlertArea  string            // opcional: el código notify.Area de la aplicación para las alertas de este módulo; "" las desactiva
}

// Module agrupa el almacén aislado por tenant y las dependencias de eventos/costos/alertas de supply_manager.
type Module struct {
	store     *orm.Store
	tenantID  string
	ids       model.IDGenerator
	pub       events.Publisher
	scope     string
	alertArea string
}

// New construye el módulo sobre db con las dependencias inyectadas.
//
// Ejemplo:
//
//	mod, err := supplymanager.New(db, supplymanager.Deps{TenantID: "t1", IDs: ids})
func New(db *orm.DB, deps Deps) (*Module, error) {
	if deps.IDs == nil {
		return nil, fmt.Err(msgNeedIDs)
	}
	return &Module{
		store:     orm.TenantStore(db, deps.TenantID, deps.IDs),
		tenantID:  deps.TenantID,
		ids:       deps.IDs,
		pub:       deps.Publisher,
		scope:     deps.MoneyScope,
		alertArea: deps.AlertArea,
	}, nil
}

// otherTenant indica si el tenant solicitado difiere del tenant del módulo.
func (m *Module) otherTenant(tenantId string) bool {
	return tenantId != "" && m.tenantID != "" && tenantId != m.tenantID
}

// ---- validaciones y ayudas internas sobre crud.Tx ----

// checkItem aplica las reglas de un artículo que las restricciones de los campos no pueden expresar.
func checkItem(p *SupplyItem) error {
	switch p.Unit {
	case UnitPiece, UnitBox, UnitPair, UnitMl, UnitGram:
		return nil
	default:
		return &model.FieldError{Field: SupplyItem_.Unit, Err: ErrUnit}
	}
}

func getItem(tx crud.Tx, id string) (SupplyItem, error) {
	var p SupplyItem
	err := tx.ReadOne(&p, id)
	if model.KindOf(err) == model.ErrorNotFound {
		return SupplyItem{}, ErrItemNotFound
	}
	if err != nil {
		return SupplyItem{}, err
	}
	return p, nil
}

func itemBySKU(tx crud.Tx, sku string) (SupplyItem, bool, error) {
	var found SupplyItem
	var ok bool
	err := tx.ReadAll(
		func() model.Model { return &SupplyItem{} },
		crud.Query{Conditions: []storage.Condition{storage.Eq(SupplyItem_.Sku, sku)}, Limit: 1},
		func(row model.Model) {
			found = *row.(*SupplyItem)
			ok = true
		},
	)
	if err != nil {
		return SupplyItem{}, false, err
	}
	return found, ok, nil
}

func getLocation(tx crud.Tx, id string) (SupplyLocation, error) {
	var l SupplyLocation
	err := tx.ReadOne(&l, id)
	if model.KindOf(err) == model.ErrorNotFound {
		return SupplyLocation{}, ErrLocationNotFound
	}
	if err != nil {
		return SupplyLocation{}, err
	}
	return l, nil
}

func locationByName(tx crud.Tx, name string) (SupplyLocation, bool, error) {
	var found SupplyLocation
	var ok bool
	err := tx.ReadAll(
		func() model.Model { return &SupplyLocation{} },
		crud.Query{Conditions: []storage.Condition{storage.Eq(SupplyLocation_.Name, name)}, Limit: 1},
		func(row model.Model) {
			found = *row.(*SupplyLocation)
			ok = true
		},
	)
	if err != nil {
		return SupplyLocation{}, false, err
	}
	return found, ok, nil
}

// locationOfRoom devuelve la ubicación activa del tenant que abastece a roomId, omitiendo exceptId.
func locationOfRoom(tx crud.Tx, roomId, exceptId string) (SupplyLocation, bool, error) {
	var found SupplyLocation
	var ok bool
	err := tx.ReadAll(
		func() model.Model { return &SupplyLocation{} },
		crud.Query{Conditions: []storage.Condition{storage.Eq(SupplyLocation_.RoomId, roomId)}, Limit: crud.MaxPage},
		func(row model.Model) {
			l := row.(*SupplyLocation)
			if !ok && l.IsActive && l.Id != exceptId {
				found = *l
				ok = true
			}
		},
	)
	if err != nil {
		return SupplyLocation{}, false, err
	}
	return found, ok, nil
}

// checkRoomFree: una ubicación activa que nombra una sala debe ser la única activa de su tenant que la nombre.
func checkRoomFree(tx crud.Tx, l *SupplyLocation) error {
	if l.RoomId == "" || !l.IsActive {
		return nil
	}
	_, found, err := locationOfRoom(tx, l.RoomId, l.Id)
	if err != nil {
		return err
	}
	if found {
		return ErrRoomTaken
	}
	return nil
}

func getBatch(tx crud.Tx, id string) (SupplyBatch, error) {
	var b SupplyBatch
	err := tx.ReadOne(&b, id)
	if model.KindOf(err) == model.ErrorNotFound {
		return SupplyBatch{}, ErrBatchNotFound
	}
	if err != nil {
		return SupplyBatch{}, err
	}
	return b, nil
}

func batchByNumber(tx crud.Tx, itemId, number string) (SupplyBatch, bool, error) {
	var found SupplyBatch
	var ok bool
	err := tx.ReadAll(
		func() model.Model { return &SupplyBatch{} },
		crud.Query{
			Conditions: []storage.Condition{
				storage.Eq(SupplyBatch_.ItemId, itemId),
				storage.Eq(SupplyBatch_.BatchNumber, number),
			},
			Limit: 1,
		},
		func(row model.Model) {
			found = *row.(*SupplyBatch)
			ok = true
		},
	)
	if err != nil {
		return SupplyBatch{}, false, err
	}
	return found, ok, nil
}

// levelAt es el nivel de stock de un lote en una ubicación; found es false cuando el lote nunca estuvo allí.
func levelAt(tx crud.Tx, locationId, batchId string) (SupplyStockLevel, bool, error) {
	var found SupplyStockLevel
	var ok bool
	err := tx.ReadAll(
		func() model.Model { return &SupplyStockLevel{} },
		crud.Query{
			Conditions: []storage.Condition{
				storage.Eq(SupplyStockLevel_.LocationId, locationId),
				storage.Eq(SupplyStockLevel_.BatchId, batchId),
			},
			Limit: 1,
		},
		func(row model.Model) {
			found = *row.(*SupplyStockLevel)
			ok = true
		},
	)
	if err != nil {
		return SupplyStockLevel{}, false, err
	}
	return found, ok, nil
}

// levelOrCreate devuelve el nivel de stock de un lote en una ubicación, creándolo con cantidad 0 y revisión 0.
func (m *Module) levelOrCreate(tx crud.Tx, locationId, batchId string, now time.Nano) (SupplyStockLevel, error) {
	level, found, err := levelAt(tx, locationId, batchId)
	if err != nil {
		return SupplyStockLevel{}, err
	}
	if found {
		return level, nil
	}
	level = SupplyStockLevel{
		Id:         m.ids.NewID(),
		TenantId:   m.tenantID,
		LocationId: locationId,
		BatchId:    batchId,
		UpdatedAt:  now,
	}
	if err := tx.Create(&level); err != nil {
		return SupplyStockLevel{}, err
	}
	return level, nil
}

var levelUpdateCols = []string{
	SupplyStockLevel_.Quantity,
	SupplyStockLevel_.Revision,
	SupplyStockLevel_.UpdatedAt,
}

// applyToLevel cambia la cantidad de un nivel de stock por quantity en la dirección d, protegido por la revisión que el llamador
// leyó: si el registro cambió desde entonces devuelve ErrConflict y no se escribe nada.
func applyToLevel(tx crud.Tx, level *SupplyStockLevel, expectedRevision int64, d stock.Direction, quantity float64, now time.Nano) error {
	var current SupplyStockLevel
	if err := tx.ReadOne(&current, level.Id); err != nil {
		return err
	}
	if current.Revision != expectedRevision {
		return ErrConflict
	}
	newQuantity, err := stock.Apply(current.Quantity, d, quantity)
	if err == stock.ErrInsufficient {
		return ErrInsufficientStock
	}
	if err != nil {
		return err
	}
	current.Quantity = newQuantity
	current.Revision++
	current.UpdatedAt = now
	if err := tx.UpdateFields(&current, current.Id, levelUpdateCols); err != nil {
		return err
	}
	*level = current
	return nil
}

// addMovement agrega una entrada al libro mayor dentro de la transacción.
func (m *Module) addMovement(tx crud.Tx, batchId, locationId string, t stock.Movement, quantity float64, docType, docId, note, by string, now time.Nano) (SupplyMovement, error) {
	mv := SupplyMovement{
		Id:                 m.ids.NewID(),
		TenantId:           m.tenantID,
		BatchId:            batchId,
		LocationId:         locationId,
		MovementType:       string(t),
		Quantity:           quantity,
		SourceDocumentType: docType,
		SourceDocumentId:   docId,
		Note:               note,
		CreatedAt:          now,
		CreatedBy:          by,
	}
	if err := tx.Create(&mv); err != nil {
		return SupplyMovement{}, err
	}
	return mv, nil
}

// lotsAt convierte el stock de un artículo en una ubicación en los lotes de los que webtyp.com/stock asigna.
func lotsAt(tx crud.Tx, itemId, locationId string) ([]stock.Lot, error) {
	var batches []*SupplyBatch
	err := tx.ReadAll(
		func() model.Model { return &SupplyBatch{} },
		crud.Query{Conditions: []storage.Condition{storage.Eq(SupplyBatch_.ItemId, itemId)}, Limit: crud.MaxPage},
		func(row model.Model) { batches = append(batches, row.(*SupplyBatch)) },
	)
	if err != nil {
		return nil, err
	}
	lots := make([]stock.Lot, 0, len(batches))
	for _, b := range batches {
		level, found, err := levelAt(tx, locationId, b.Id)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		lots = append(lots, stock.Lot{ID: b.Id, Expiry: b.ExpirationDate, Quantity: level.Quantity})
	}
	return lots, nil
}

// ---- motor único de operaciones de stock (usado por SupplyOperation.Create y los métodos exportados) ----

func joinIDs(movements []SupplyMovement) string {
	var out string
	for i, mv := range movements {
		if i > 0 {
			out += ","
		}
		out += mv.Id
	}
	return out
}

func (m *Module) runOperation(tx crud.Tx, op *SupplyOperation, now time.Nano) ([]SupplyMovement, []int64, error) {
	var (
		movements []SupplyMovement
		costs     []int64
		err       error
	)
	switch op.Kind {
	case OperationReceive:
		var mv SupplyMovement
		mv, err = m.opReceive(tx, op, now)
		if err == nil {
			movements = []SupplyMovement{mv}
		}
	case OperationEntry:
		var mv SupplyMovement
		mv, err = m.opEntry(tx, op, now)
		if err == nil {
			movements = []SupplyMovement{mv}
		}
	case OperationOutput:
		movements, costs, err = m.opOutput(tx, op, now)
	case OperationTransfer:
		movements, err = m.opTransfer(tx, op, now)
	default:
		return nil, nil, &model.FieldError{Field: SupplyOperation_.Kind, Err: ErrOperationKind}
	}
	if err != nil {
		return nil, nil, err
	}
	op.MovementIds = joinIDs(movements)
	op.CreatedAt = now
	return movements, costs, nil
}

func (m *Module) opReceive(tx crud.Tx, op *SupplyOperation, now time.Nano) (SupplyMovement, error) {
	if op.Quantity <= 0 {
		return SupplyMovement{}, model.Invalid(stock.ErrQuantity)
	}
	if op.BatchNumber == "" {
		return SupplyMovement{}, ErrBatchNumber
	}
	if op.ExpirationDate < 0 {
		return SupplyMovement{}, ErrExpiry
	}
	if op.UnitCost < 0 {
		return SupplyMovement{}, ErrUnitCost
	}
	item, err := getItem(tx, op.ItemId)
	if err != nil {
		return SupplyMovement{}, err
	}
	if !item.IsActive {
		return SupplyMovement{}, ErrItemInactive
	}
	location, err := getLocation(tx, op.LocationId)
	if err != nil {
		return SupplyMovement{}, err
	}
	if !location.IsActive {
		return SupplyMovement{}, ErrLocationInactive
	}
	batch, found, err := batchByNumber(tx, op.ItemId, op.BatchNumber)
	if err != nil {
		return SupplyMovement{}, err
	}
	if found {
		if batch.ExpirationDate != op.ExpirationDate {
			return SupplyMovement{}, ErrBatchExpiryMismatch
		}
		if op.UnitCost != 0 && batch.UnitCost != 0 && batch.UnitCost != op.UnitCost {
			return SupplyMovement{}, ErrBatchCostMismatch
		}
	} else {
		batch = SupplyBatch{
			Id:             m.ids.NewID(),
			TenantId:       m.tenantID,
			ItemId:         op.ItemId,
			BatchNumber:    op.BatchNumber,
			ExpirationDate: op.ExpirationDate,
			UnitCost:       op.UnitCost,
			IsActive:       true,
			UpdatedAt:      now,
		}
		if err := tx.Create(&batch); err != nil {
			return SupplyMovement{}, err
		}
	}
	level, err := m.levelOrCreate(tx, op.LocationId, batch.Id, now)
	if err != nil {
		return SupplyMovement{}, err
	}
	if err := applyToLevel(tx, &level, level.Revision, stock.In, op.Quantity, now); err != nil {
		return SupplyMovement{}, err
	}
	return m.addMovement(tx, batch.Id, op.LocationId, stock.Purchase, op.Quantity, op.SourceDocumentType, op.SourceDocumentId, op.Note, op.ActorId, now)
}

func (m *Module) opEntry(tx crud.Tx, op *SupplyOperation, now time.Nano) (SupplyMovement, error) {
	if op.Quantity <= 0 {
		return SupplyMovement{}, &model.FieldError{Field: SupplyOperation_.Quantity, Err: model.Invalid(stock.ErrQuantity)}
	}
	if _, err := getItem(tx, op.ItemId); err != nil {
		return SupplyMovement{}, err
	}
	if _, err := getLocation(tx, op.LocationId); err != nil {
		return SupplyMovement{}, err
	}
	batch, err := getBatch(tx, op.BatchId)
	if err != nil {
		return SupplyMovement{}, err
	}
	if batch.ItemId != op.ItemId {
		return SupplyMovement{}, ErrBatchNotFound
	}
	level, err := m.levelOrCreate(tx, op.LocationId, batch.Id, now)
	if err != nil {
		return SupplyMovement{}, err
	}
	if err := applyToLevel(tx, &level, level.Revision, stock.In, op.Quantity, now); err != nil {
		return SupplyMovement{}, err
	}
	return m.addMovement(tx, batch.Id, op.LocationId, stock.AdjustIn, op.Quantity, "", "", op.Note, op.ActorId, now)
}

func (m *Module) opOutput(tx crud.Tx, op *SupplyOperation, now time.Nano) ([]SupplyMovement, []int64, error) {
	if op.Quantity <= 0 {
		return nil, nil, &model.FieldError{Field: SupplyOperation_.Quantity, Err: model.Invalid(stock.ErrQuantity)}
	}
	t := stock.Movement(op.MovementType)
	if t != stock.InternalUse && t != stock.AdjustOut {
		return nil, nil, &model.FieldError{Field: SupplyOperation_.MovementType, Err: ErrMovementType}
	}
	if _, err := getItem(tx, op.ItemId); err != nil {
		return nil, nil, err
	}
	if _, err := getLocation(tx, op.LocationId); err != nil {
		return nil, nil, err
	}

	var takes []stock.Take
	if op.BatchId == "" {
		lots, err := lotsAt(tx, op.ItemId, op.LocationId)
		if err != nil {
			return nil, nil, err
		}
		allocateAt := time.NowUnix()
		if t == stock.AdjustOut {
			allocateAt = 0 // una baja puede tomar stock vencido: con now = 0 ningún lote cuenta como vencido
		}
		takes, err = stock.Allocate(lots, op.Quantity, allocateAt)
		if err == stock.ErrInsufficient {
			return nil, nil, ErrInsufficientStock
		}
		if err != nil {
			return nil, nil, err
		}
	} else {
		batch, err := getBatch(tx, op.BatchId)
		if err != nil {
			return nil, nil, err
		}
		if batch.ItemId != op.ItemId {
			return nil, nil, ErrBatchNotFound
		}
		level, found, err := levelAt(tx, op.LocationId, batch.Id)
		if err != nil {
			return nil, nil, err
		}
		if !found || level.Quantity < op.Quantity {
			return nil, nil, ErrInsufficientStock
		}
		if t != stock.AdjustOut && (stock.Lot{Expiry: batch.ExpirationDate}).Expired(time.NowUnix()) {
			return nil, nil, ErrBatchExpired
		}
		takes = []stock.Take{{LotID: batch.Id, Quantity: op.Quantity}}
	}

	var out []SupplyMovement
	var costs []int64
	for _, take := range takes {
		batch, err := getBatch(tx, take.LotID)
		if err != nil {
			return nil, nil, err
		}
		level, found, err := levelAt(tx, op.LocationId, take.LotID)
		if err != nil {
			return nil, nil, err
		}
		if !found {
			return nil, nil, ErrInsufficientStock
		}
		if err := applyToLevel(tx, &level, level.Revision, stock.Out, take.Quantity, now); err != nil {
			return nil, nil, err
		}
		mv, err := m.addMovement(tx, take.LotID, op.LocationId, t, take.Quantity, op.SourceDocumentType, op.SourceDocumentId, op.Note, op.ActorId, now)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, mv)
		costs = append(costs, batch.UnitCost)
	}
	return out, costs, nil
}

func (m *Module) opTransfer(tx crud.Tx, op *SupplyOperation, now time.Nano) ([]SupplyMovement, error) {
	if op.Quantity <= 0 {
		return nil, &model.FieldError{Field: SupplyOperation_.Quantity, Err: model.Invalid(stock.ErrQuantity)}
	}
	if op.FromLocationId == op.ToLocationId {
		return nil, ErrSameLocation
	}
	if _, err := getItem(tx, op.ItemId); err != nil {
		return nil, err
	}
	if _, err := getLocation(tx, op.FromLocationId); err != nil {
		return nil, err
	}
	to, err := getLocation(tx, op.ToLocationId)
	if err != nil {
		return nil, err
	}
	if !to.IsActive {
		return nil, ErrLocationInactive
	}
	lots, err := lotsAt(tx, op.ItemId, op.FromLocationId)
	if err != nil {
		return nil, err
	}
	takes, err := stock.Allocate(lots, op.Quantity, time.NowUnix())
	if err == stock.ErrInsufficient {
		return nil, ErrInsufficientStock
	}
	if err != nil {
		return nil, err
	}
	var out []SupplyMovement
	for _, take := range takes {
		src, found, err := levelAt(tx, op.FromLocationId, take.LotID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, ErrInsufficientStock
		}
		if err := applyToLevel(tx, &src, src.Revision, stock.Out, take.Quantity, now); err != nil {
			return nil, err
		}
		dst, err := m.levelOrCreate(tx, op.ToLocationId, take.LotID, now)
		if err != nil {
			return nil, err
		}
		if err := applyToLevel(tx, &dst, dst.Revision, stock.In, take.Quantity, now); err != nil {
			return nil, err
		}
		mvOut, err := m.addMovement(tx, take.LotID, op.FromLocationId, stock.TransferOut, take.Quantity, "", "", op.Note, op.ActorId, now)
		if err != nil {
			return nil, err
		}
		mvIn, err := m.addMovement(tx, take.LotID, op.ToLocationId, stock.TransferIn, take.Quantity, "", "", op.Note, op.ActorId, now)
		if err != nil {
			return nil, err
		}
		out = append(out, mvOut, mvIn)
	}
	return out, nil
}

// ---- métodos exportados de stock (conservan sus firmas para otros módulos y seeds) ----

// ReceiveStock añade stock de un artículo a una ubicación: encuentra o crea el lote, añade la cantidad
// al nivel (ubicación, lote) y registra un movimiento stock.Purchase en una sola transacción.
//
// Ejemplo:
//
//	mov, err := m.ReceiveStock(ReceiveStockArgs{TenantId: "t1", ItemId: "1", LocationId: "2", Quantity: 10, BatchNumber: NoBatchNumber})
func (m *Module) ReceiveStock(a ReceiveStockArgs) (SupplyMovement, error) {
	if m.otherTenant(a.TenantId) {
		return SupplyMovement{}, ErrItemNotFound
	}
	op := SupplyOperation{
		Kind:               OperationReceive,
		ItemId:             a.ItemId,
		LocationId:         a.LocationId,
		BatchNumber:        a.BatchNumber,
		ExpirationDate:     a.ExpirationDate,
		UnitCost:           a.UnitCost,
		Quantity:           a.Quantity,
		SourceDocumentType: a.SourceDocumentType,
		SourceDocumentId:   a.SourceDocumentId,
		Note:               a.Note,
		ActorId:            a.CreatedBy,
	}
	var out []SupplyMovement
	err := m.store.Atomic(func(tx crud.Tx) error {
		var runErr error
		out, _, runErr = m.runOperation(tx, &op, time.NowNano())
		return runErr
	})
	if err != nil {
		return SupplyMovement{}, err
	}
	m.publish(out[0])
	return out[0], nil
}

// RegisterEntry añade a un lote existente: una corrección de entrada (stock.AdjustIn).
//
// Ejemplo:
//
//	mov, err := m.RegisterEntry(RegisterEntryArgs{TenantId: "t1", ItemId: "1", LocationId: "2", BatchId: "3", Quantity: 5})
func (m *Module) RegisterEntry(a RegisterEntryArgs) (SupplyMovement, error) {
	if m.otherTenant(a.TenantId) {
		return SupplyMovement{}, ErrItemNotFound
	}
	op := SupplyOperation{
		Kind:       OperationEntry,
		ItemId:     a.ItemId,
		LocationId: a.LocationId,
		BatchId:    a.BatchId,
		Quantity:   a.Quantity,
		Note:       a.Note,
		ActorId:    a.CreatedBy,
	}
	var out []SupplyMovement
	err := m.store.Atomic(func(tx crud.Tx) error {
		var runErr error
		out, _, runErr = m.runOperation(tx, &op, time.NowNano())
		return runErr
	})
	if err != nil {
		return SupplyMovement{}, err
	}
	m.publish(out[0])
	return out[0], nil
}

// RegisterOutput saca stock: un uso interno (stock.InternalUse) o una baja (stock.AdjustOut).
// Sin batch_id asigna por primero en vencer, primero en salir (stock.Allocate).
//
// Ejemplo:
//
//	movs, err := m.RegisterOutput(RegisterOutputArgs{TenantId: "t1", ItemId: "1", LocationId: "2", Quantity: 2, MovementType: string(stock.InternalUse)})
func (m *Module) RegisterOutput(a RegisterOutputArgs) ([]SupplyMovement, error) {
	if m.otherTenant(a.TenantId) {
		return nil, ErrItemNotFound
	}
	before, err := m.totalItem(a.TenantId, a.ItemId)
	if err != nil {
		return nil, err
	}
	op := SupplyOperation{
		Kind:               OperationOutput,
		ItemId:             a.ItemId,
		LocationId:         a.LocationId,
		BatchId:            a.BatchId,
		Quantity:           a.Quantity,
		MovementType:       a.MovementType,
		SourceDocumentType: a.SourceDocumentType,
		SourceDocumentId:   a.SourceDocumentId,
		Note:               a.Note,
		ActorId:            a.CreatedBy,
	}
	var out []SupplyMovement
	var costs []int64
	err = m.store.Atomic(func(tx crud.Tx) error {
		var runErr error
		out, costs, runErr = m.runOperation(tx, &op, time.NowNano())
		return runErr
	})
	if err != nil {
		return nil, err
	}
	for _, mv := range out {
		m.publish(mv)
	}
	if err := m.publishCosts(out, costs); err != nil {
		return out, err
	}
	if len(out) > 0 {
		item, err := m.GetItem(a.TenantId, a.ItemId)
		if err != nil {
			return out, err
		}
		after, err := m.totalItem(a.TenantId, a.ItemId)
		if err != nil {
			return out, err
		}
		if stock.CrossedLow(before, after, item.MinQuantity) {
			alertErr := m.raise(notify.Alert{
				Code:    AlertBelowMinimum,
				Subject: item.Name,
				Body:    fmt.Sprintf(msgBelowMinimum, after, item.Unit, item.MinQuantity),
				Source:  notify.Ref{Type: alertSourceItem, ID: item.Id},
			})
			if alertErr != nil {
				return out, alertErr
			}
		}
	}
	return out, nil
}

// TransferStock mueve el stock de un artículo entre dos ubicaciones en una sola transacción.
//
// Ejemplo:
//
//	movs, err := m.TransferStock(TransferStockArgs{TenantId: "t1", ItemId: "1", FromLocationId: "2", ToLocationId: "3", Quantity: 5})
func (m *Module) TransferStock(a TransferStockArgs) ([]SupplyMovement, error) {
	if m.otherTenant(a.TenantId) {
		return nil, ErrItemNotFound
	}
	op := SupplyOperation{
		Kind:           OperationTransfer,
		ItemId:         a.ItemId,
		FromLocationId: a.FromLocationId,
		ToLocationId:   a.ToLocationId,
		Quantity:       a.Quantity,
		Note:           a.Note,
		ActorId:        a.CreatedBy,
	}
	var out []SupplyMovement
	err := m.store.Atomic(func(tx crud.Tx) error {
		var runErr error
		out, _, runErr = m.runOperation(tx, &op, time.NowNano())
		return runErr
	})
	if err != nil {
		return nil, err
	}
	for _, mv := range out {
		m.publish(mv)
	}
	return out, nil
}

// UseInRoom saca la cantidad de un artículo de la ubicación que abastece a roomId, como consumo interno,
// devolviendo el costo en pesos enteros.
//
// Ejemplo:
//
//	cost, err := m.UseInRoom("t1", "r1", "1", 2, "clinical_encounter", "doc1", "user1")
func (m *Module) UseInRoom(tenantId, roomId, itemId string, quantity float64, docType, docId, by string) (int64, error) {
	if m.otherTenant(tenantId) {
		return 0, ErrNoLocationForRoom
	}
	loc, found, err := locationOfRoom(m.store, roomId, "")
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, ErrNoLocationForRoom
	}
	movements, outErr := m.RegisterOutput(RegisterOutputArgs{
		TenantId:           tenantId,
		ItemId:             itemId,
		LocationId:         loc.Id,
		Quantity:           quantity,
		MovementType:       string(stock.InternalUse),
		SourceDocumentType: docType,
		SourceDocumentId:   docId,
		CreatedBy:          by,
	})
	if len(movements) == 0 {
		return 0, outErr
	}
	var cost int64
	for _, mv := range movements {
		batch, err := m.GetBatch(tenantId, mv.BatchId)
		if err != nil {
			return cost, err
		}
		cost += int64(float64(batch.UnitCost)*mv.Quantity + 0.5)
	}
	return cost, outErr
}

// ---- eventos y hechos de costo ----

func (m *Module) publish(mv SupplyMovement) {
	if m.pub != nil {
		m.pub.Publish(events.Event{Topic: TopicMovementRegistered, Payload: &mv})
	}
}

// publishCosts anuncia lo que un consumo gastó, al costo: un hecho money.Consumed por cada movimiento con costo unitario.
func (m *Module) publishCosts(movements []SupplyMovement, unitCosts []int64) error {
	if m.pub == nil || m.scope == "" {
		return nil
	}
	for i, mv := range movements {
		amount := int64(float64(unitCosts[i])*mv.Quantity + 0.5)
		if amount <= 0 {
			continue
		}
		price, err := money.New(amount, money.CLP)
		if err != nil {
			return fmt.Err(msgPublishCost, err)
		}
		fact := money.Fact{
			Kind:   money.Consumed,
			Side:   money.Outflow,
			Amount: price,
			Scope:  m.scope,
			Source: money.Ref{Type: sourceType, ID: mv.Id},
			At:     mv.CreatedAt.Unix(),
		}
		if err := money.Publish(m.pub, fact); err != nil {
			return fmt.Err(msgPublishCost, err)
		}
	}
	return nil
}
