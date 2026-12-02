// Root-level test (justified): exercises the unexported applyToLevel — the public API cannot force a stale revision.

package supplymanager

import (
	"testing"

	"webtyp.com/crud"
	"webtyp.com/events/inprocess"
	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/orm"
	"webtyp.com/stock"
	"webtyp.com/storage/mem"
	"webtyp.com/time"
)

type countingIDs struct{ n int }

func (g *countingIDs) NewID() string {
	g.n++
	return "id-" + fmt.Convert(g.n).String()
}

func TestApplyToLevel_StaleRevisionIsAConflict(t *testing.T) {
	const tenant = "t1"
	m, err := New(orm.New(mem.New()), Deps{TenantID: tenant, IDs: &countingIDs{}, Publisher: &inprocess.Broker{}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.ImportItem(SupplyItem{TenantId: tenant, Sku: "p1", Name: "P", Unit: UnitBox, IsActive: true})
	if err != nil {
		t.Fatal(err)
	}
	l, err := m.ImportLocation(SupplyLocation{TenantId: tenant, Name: "Store", IsActive: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.ReceiveStock(ReceiveStockArgs{TenantId: tenant, ItemId: p.Id, LocationId: l.Id, BatchNumber: "L1", ExpirationDate: time.NowUnix() + 30*time.Day, Quantity: 10}); err != nil {
		t.Fatal(err)
	}

	stocks, err := m.ListStock(ListStockArgs{TenantId: tenant})
	if err != nil || len(stocks) != 1 {
		t.Fatalf("one level expected: %v, %v", stocks, err)
	}
	level := stocks[0]
	read := level.Revision // lo que leyó un escritor concurrente

	// otro escritor cambia el nivel primero: la revisión avanza
	err = m.store.Atomic(func(tx crud.Tx) error { return applyToLevel(tx, &level, read, stock.In, 1, time.NowNano()) })
	if err != nil {
		t.Fatalf("the first writer must succeed: %v", err)
	}

	// el segundo escritor todavía tiene la revisión vieja
	stale := level
	err = m.store.Atomic(func(tx crud.Tx) error { return applyToLevel(tx, &stale, read, stock.In, 1, time.NowNano()) })
	if model.KindOf(err) != model.ErrorConflict {
		t.Errorf("a stale revision: got %v, want ErrConflict", err)
	}
	after, _ := m.ListStock(ListStockArgs{TenantId: tenant})
	if len(after) != 1 || after[0].Quantity != 11 {
		t.Errorf("the conflict must not change the quantity (11 expected), got %+v", after)
	}
}
