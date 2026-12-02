package tests

import (
	"strings"
	"testing"

	supplymanager "github.com/veltylabs/supply_manager"
	"webtyp.com/crud"
	"webtyp.com/events"
	"webtyp.com/events/inprocess"
	"webtyp.com/model"
	"webtyp.com/orm"
	"webtyp.com/router"
	"webtyp.com/stock"
	"webtyp.com/storage/mem"
	"webtyp.com/time"
)

func opOf(entity string, a model.Action) router.Operation {
	return router.Operation{Module: supplymanager.ModelName, Entity: entity, Action: a}
}

func callOp(t *testing.T, caller router.Caller, op router.Operation, args model.Encodable, into model.Decodable) error {
	t.Helper()
	var err error
	caller.Call(op, args, into, func(e error) { err = e })
	return err
}

func TestTenant_ReadOtherTenantIsNotFound(t *testing.T) {
	db := orm.New(mem.New())
	modA, err := supplymanager.New(db, supplymanager.Deps{TenantID: "tenant-a", IDs: &testIDGen{}})
	if err != nil {
		t.Fatal(err)
	}
	modB, err := supplymanager.New(db, supplymanager.Deps{TenantID: "tenant-b", IDs: &testIDGen{}})
	if err != nil {
		t.Fatal(err)
	}

	callerA := crud.LoopbackActingAs(nil, "u1", modA)
	var created supplymanager.SupplyItem
	err = callOp(t, callerA, opOf("supply_item", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyItem{
			Id: "item-a1", Sku: "SKU-A1", Name: "Guantes A", Unit: supplymanager.UnitBox, IsActive: true,
		}}}, &created)
	if err != nil {
		t.Fatalf("create in tenant-a: %v", err)
	}

	callerB := crud.LoopbackActingAs(nil, "u1", modB)
	var got supplymanager.SupplyItemList
	err = callOp(t, callerB, opOf("supply_item", model.Read), &crud.ReadArgs{ID: "item-a1"}, &got)
	if model.KindOf(err) != model.ErrorNotFound {
		t.Fatalf("read from tenant-b: got err=%v (rows=%d), want ErrorNotFound", err, len(got))
	}
}

func TestItem_CrudAndPublish(t *testing.T) {
	pub := &inprocess.Broker{}
	var changes []*crud.Change
	pub.Subscribe(crud.Topic(supplymanager.ModelName, "supply_item", model.Create), func(e events.Event) {
		changes = append(changes, e.Payload.(*crud.Change))
	})

	m := newModule(t)
	caller := crud.LoopbackActingAs(pub, "u1", m)

	var created supplymanager.SupplyItem
	err := callOp(t, caller, opOf("supply_item", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyItem{
			Id: "i1", Sku: "GAUZE-1", Name: "Gasa", Unit: supplymanager.UnitBox, IsActive: true,
		}}}, &created)
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("expected 1 published crud.Change, got %d", len(changes))
	}

	// SKU duplicado debe rechazarse con conflicto.
	err = callOp(t, caller, opOf("supply_item", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyItem{
			Id: "i2", Sku: "GAUZE-1", Name: "Otra gasa", Unit: supplymanager.UnitBox, IsActive: true,
		}}}, nil)
	if model.KindOf(err) != model.ErrorConflict {
		t.Fatalf("duplicate SKU: got %v, want ErrorConflict", err)
	}

	// Desactivar vía Update(["is_active"]).
	err = callOp(t, caller, opOf("supply_item", model.Update),
		&crud.UpdateArgs{IDs: []string{"i1"}, Fields: []string{"is_active"}, Record: &supplymanager.SupplyItem{IsActive: false}}, nil)
	if err != nil {
		t.Fatalf("deactivate item: %v", err)
	}
	var one supplymanager.SupplyItemList
	if err := callOp(t, caller, opOf("supply_item", model.Read), &crud.ReadArgs{ID: "i1"}, &one); err != nil {
		t.Fatalf("read item: %v", err)
	}
	if len(one) != 1 || one[0].IsActive {
		t.Fatalf("expected inactive item, got %+v", one)
	}

	// Borrar artículo sin lotes debe permitirse.
	if err := callOp(t, caller, opOf("supply_item", model.Delete), &crud.DeleteArgs{IDs: []string{"i1"}}, nil); err != nil {
		t.Fatalf("delete unused item: %v", err)
	}
}

func TestOperation_ReceiveCreatesBatchAndLevel(t *testing.T) {
	m := newModule(t)
	item := newItem(t, m, "REC-1")
	loc := newLocation(t, m, "Bodega")
	caller := crud.LoopbackActingAs(nil, "u1", m)

	var created supplymanager.SupplyOperation
	err := callOp(t, caller, opOf("supply_operation", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyOperation{
			Id:          "op-1",
			Kind:        supplymanager.OperationReceive,
			ItemId:      item.Id,
			LocationId:  loc.Id,
			BatchNumber: "LOT-1",
			Quantity:    15,
		}}}, &created)
	if err != nil {
		t.Fatalf("receive operation: %v", err)
	}
	if created.MovementIds == "" {
		t.Fatalf("expected saved operation with movement_ids, got %+v", created)
	}

	batches, err := m.ListBatches(testTenant, item.Id)
	if err != nil || len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d (err=%v)", len(batches), err)
	}
	levels, err := m.ListStock(supplymanager.ListStockArgs{TenantId: testTenant, ItemId: item.Id, LocationId: loc.Id})
	if err != nil || len(levels) != 1 || levels[0].Quantity != 15 {
		t.Fatalf("expected stock level 15, got %+v (err=%v)", levels, err)
	}
	movs, err := m.ListMovements(supplymanager.ListMovementsArgs{TenantId: testTenant, ItemId: item.Id})
	if err != nil || len(movs) != 1 {
		t.Fatalf("expected 1 movement, got %d (err=%v)", len(movs), err)
	}
	if created.MovementIds != movs[0].Id {
		t.Errorf("operation movement_ids = %q, want %q", created.MovementIds, movs[0].Id)
	}

	// Un artículo con lotes no puede borrarse.
	err = callOp(t, caller, opOf("supply_item", model.Delete), &crud.DeleteArgs{IDs: []string{item.Id}}, nil)
	if model.KindOf(err) != model.ErrorInvalid {
		t.Errorf("delete item with batches: got %v, want ErrorInvalid", err)
	}
}

func TestOperation_OutputFirstExpiryFirst(t *testing.T) {
	m := newModule(t)
	item := newItem(t, m, "FEFO-1")
	loc := newLocation(t, m, "Bodega")
	caller := crud.LoopbackActingAs(nil, "u1", m)
	now := time.NowUnix()

	for _, rec := range []struct {
		id, batch string
		exp       time.Unix
	}{
		{"op-r1", "L-DAY5", now + 5*time.Day},
		{"op-r2", "L-DAY2", now + 2*time.Day},
	} {
		err := callOp(t, caller, opOf("supply_operation", model.Create),
			&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyOperation{
				Id:             rec.id,
				Kind:           supplymanager.OperationReceive,
				ItemId:         item.Id,
				LocationId:     loc.Id,
				BatchNumber:    rec.batch,
				ExpirationDate: rec.exp,
				Quantity:       5,
			}}}, nil)
		if err != nil {
			t.Fatalf("receive %s: %v", rec.batch, err)
		}
	}

	var outOp supplymanager.SupplyOperation
	err := callOp(t, caller, opOf("supply_operation", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyOperation{
			Id:           "op-out",
			Kind:         supplymanager.OperationOutput,
			ItemId:       item.Id,
			LocationId:   loc.Id,
			Quantity:     3,
			MovementType: string(stock.InternalUse),
		}}}, &outOp)
	if err != nil {
		t.Fatalf("output operation: %v", err)
	}

	batches, _ := m.ListBatches(testTenant, item.Id)
	byNumber := map[string]string{}
	for _, b := range batches {
		byNumber[b.BatchNumber] = b.Id
	}
	levels, _ := m.ListStock(supplymanager.ListStockArgs{TenantId: testTenant, ItemId: item.Id, LocationId: loc.Id})
	qtyByBatch := map[string]float64{}
	for _, l := range levels {
		qtyByBatch[l.BatchId] = l.Quantity
	}
	if qtyByBatch[byNumber["L-DAY2"]] != 2 {
		t.Errorf("day-2 batch quantity = %v, want 2", qtyByBatch[byNumber["L-DAY2"]])
	}
	if qtyByBatch[byNumber["L-DAY5"]] != 5 {
		t.Errorf("day-5 batch quantity = %v, want 5", qtyByBatch[byNumber["L-DAY5"]])
	}
}

func TestOperation_OutputNeverNegative(t *testing.T) {
	m := newModule(t)
	item := newItem(t, m, "NEG-1")
	loc := newLocation(t, m, "Bodega")
	caller := crud.LoopbackActingAs(nil, "u1", m)

	if err := callOp(t, caller, opOf("supply_operation", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyOperation{
			Id: "op-r", Kind: supplymanager.OperationReceive, ItemId: item.Id, LocationId: loc.Id, BatchNumber: "L1", Quantity: 4,
		}}}, nil); err != nil {
		t.Fatal(err)
	}

	err := callOp(t, caller, opOf("supply_operation", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyOperation{
			Id: "op-o", Kind: supplymanager.OperationOutput, ItemId: item.Id, LocationId: loc.Id, Quantity: 10, MovementType: string(stock.InternalUse),
		}}}, nil)
	if model.KindOf(err) != model.ErrorInvalid {
		t.Fatalf("output > stock: got %v, want ErrorInvalid", err)
	}
	levels, _ := m.ListStock(supplymanager.ListStockArgs{TenantId: testTenant, ItemId: item.Id, LocationId: loc.Id})
	if len(levels) != 1 || levels[0].Quantity != 4 {
		t.Errorf("stock must remain 4, got %+v", levels)
	}
	movs, _ := m.ListMovements(supplymanager.ListMovementsArgs{TenantId: testTenant, ItemId: item.Id})
	if len(movs) != 1 {
		t.Errorf("no movement must be added on failure; got %d movements", len(movs))
	}
}

func TestOperation_TransferMovesBetweenLocations(t *testing.T) {
	m := newModule(t)
	item := newItem(t, m, "TRF-1")
	locA := newLocation(t, m, "Loc A")
	locB := newLocation(t, m, "Loc B")
	caller := crud.LoopbackActingAs(nil, "u1", m)

	if err := callOp(t, caller, opOf("supply_operation", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyOperation{
			Id: "op-r", Kind: supplymanager.OperationReceive, ItemId: item.Id, LocationId: locA.Id, BatchNumber: "L1", Quantity: 5,
		}}}, nil); err != nil {
		t.Fatal(err)
	}

	var trf supplymanager.SupplyOperation
	if err := callOp(t, caller, opOf("supply_operation", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyOperation{
			Id: "op-t", Kind: supplymanager.OperationTransfer, ItemId: item.Id, FromLocationId: locA.Id, ToLocationId: locB.Id, Quantity: 2,
		}}}, &trf); err != nil {
		t.Fatalf("transfer operation: %v", err)
	}
	if len(strings.Split(trf.MovementIds, ",")) != 2 {
		t.Errorf("transfer must record 2 movement ids, got %+v", trf)
	}

	lvA, _ := m.ListStock(supplymanager.ListStockArgs{TenantId: testTenant, ItemId: item.Id, LocationId: locA.Id})
	lvB, _ := m.ListStock(supplymanager.ListStockArgs{TenantId: testTenant, ItemId: item.Id, LocationId: locB.Id})
	if len(lvA) != 1 || lvA[0].Quantity != 3 {
		t.Errorf("locA quantity = %+v, want 3", lvA)
	}
	if len(lvB) != 1 || lvB[0].Quantity != 2 {
		t.Errorf("locB quantity = %+v, want 2", lvB)
	}
}

func TestOperation_UnknownKindRejected(t *testing.T) {
	m := newModule(t)
	item := newItem(t, m, "UNK-1")
	caller := crud.LoopbackActingAs(nil, "u1", m)

	err := callOp(t, caller, opOf("supply_operation", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyOperation{
			Id: "op-x", Kind: "x", ItemId: item.Id, Quantity: 1,
		}}}, nil)
	if model.KindOf(err) != model.ErrorInvalid {
		t.Fatalf("unknown kind: got %v, want ErrorInvalid", err)
	}
	if fe, ok := err.(interface{ FailedField() string }); !ok || fe.FailedField() != "kind" {
		t.Errorf("expected field error on kind, got %T %v", err, err)
	}
}

func TestMovement_NoWriteOperations(t *testing.T) {
	m := newModule(t)
	caller := crud.LoopbackActingAs(nil, "u1", m)

	err := callOp(t, caller, opOf("supply_movement", model.Create),
		&crud.CreateArgs{Records: []model.Model{&supplymanager.SupplyMovement{Id: "m1"}}}, nil)
	if err == nil {
		t.Fatal("supply_movement is read-only; Create must fail")
	}
}

func TestReadModel_LowStock(t *testing.T) {
	m := newModule(t)
	loc := newLocation(t, m, "Bodega")
	item, err := m.ImportItem(supplymanager.SupplyItem{
		TenantId: testTenant, Sku: "LOW-1", Name: "Jeringa", Unit: supplymanager.UnitPiece, MinQuantity: 10, IsActive: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.ReceiveStock(supplymanager.ReceiveStockArgs{
		TenantId: testTenant, ItemId: item.Id, LocationId: loc.Id, BatchNumber: "L1", Quantity: 4,
	}); err != nil {
		t.Fatal(err)
	}

	caller := crud.LoopbackActingAs(nil, "u1", m)
	var low supplymanager.LowStockList
	if err := callOp(t, caller, opOf("low_stock", model.Read), &crud.ReadArgs{Limit: 50}, &low); err != nil {
		t.Fatalf("read low_stock: %v", err)
	}
	if len(low) != 1 || low[0].ItemId != item.Id || low[0].Total != 4 {
		t.Fatalf("unexpected low_stock result: %+v", low)
	}
}

func TestReadModel_ExpiringStock(t *testing.T) {
	m := newModule(t)
	loc := newLocation(t, m, "Bodega")
	item := newItem(t, m, "EXP-1")
	if _, err := m.ReceiveStock(supplymanager.ReceiveStockArgs{
		TenantId: testTenant, ItemId: item.Id, LocationId: loc.Id, BatchNumber: "L1",
		ExpirationDate: time.NowUnix() + 5*time.Day, Quantity: 2,
	}); err != nil {
		t.Fatal(err)
	}

	caller := crud.LoopbackActingAs(nil, "u1", m)
	var exp supplymanager.ExpiringStockList
	err := callOp(t, caller, opOf("expiring_stock", model.Read),
		&crud.ReadArgs{Filter: &supplymanager.ExpiringStock{WithinDays: 10}, Limit: 50}, &exp)
	if err != nil {
		t.Fatalf("read expiring_stock: %v", err)
	}
	if len(exp) != 1 || exp[0].ItemId != item.Id {
		t.Fatalf("unexpected expiring_stock result: %+v", exp)
	}
}
