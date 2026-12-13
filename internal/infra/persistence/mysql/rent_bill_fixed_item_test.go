package mysql

import (
	"context"
	"reflect"
	"testing"
	"time"

	domainrentbill "github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

func TestRentBillRepositoryFixedSnapshotsRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	q := query.Use(db)
	owner := testAccountID("owner")
	room := createBillingTestRoom(t, db, q, owner, "owned", nil)
	repo := NewRentBillRepository(db)
	want := []domainrentbill.FixedItemSnapshot{
		{MeterItemID: 1, Code: "物业费", Amount: 3500},
		{MeterItemID: 2, Code: "免费服务", Amount: 0},
	}
	bill, err := repo.Create(ctx, owner, &domainrentbill.RentBill{
		RoomID: room.ID, PeriodMonth: "2026-10", Status: domainrentbill.StatusUnpaid,
		BaseRent: 100000, FixedFee: 3500, FixedItems: want, TotalAmount: 103500,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertFixedBillSnapshot(t, bill, 3500, want)
	for _, getter := range []struct {
		name string
		load func() (*domainrentbill.RentBill, error)
	}{
		{name: "Get", load: func() (*domainrentbill.RentBill, error) { return repo.Get(ctx, owner, bill.ID) }},
		{name: "GetByID", load: func() (*domainrentbill.RentBill, error) { return repo.GetByID(ctx, bill.ID) }},
		{name: "GetByRoomPeriod", load: func() (*domainrentbill.RentBill, error) {
			return repo.GetByRoomPeriod(ctx, owner, room.ID, bill.PeriodMonth)
		}},
	} {
		t.Run(getter.name, func(t *testing.T) {
			stored, err := getter.load()
			if err != nil {
				t.Fatal(err)
			}
			assertFixedBillSnapshot(t, stored, 3500, want)
		})
	}
	listed, err := repo.List(ctx, owner, domainrentbill.ListQuery{})
	if err != nil || len(listed) != 1 {
		t.Fatalf("List = %+v, %v", listed, err)
	}
	assertFixedBillSnapshot(t, listed[0], 3500, want)
	if err := bill.MarkPaid(time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	paid, err := repo.Update(ctx, owner, bill)
	if err != nil {
		t.Fatal(err)
	}
	assertFixedBillSnapshot(t, paid, 3500, want)
	if paid.Status != domainrentbill.StatusPaid || paid.TotalAmount != 103500 {
		t.Fatalf("paid bill = %+v", paid)
	}
}

func TestRentBillRepositoryFixedSnapshotsNullAndEmpty(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		items []domainrentbill.FixedItemSnapshot
	}{
		{name: "legacy", items: nil},
		{name: "no fixed items", items: []domainrentbill.FixedItemSnapshot{}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ctx := context.Background()
			db := newTestDB(t)
			q := query.Use(db)
			owner := testAccountID("owner")
			room := createBillingTestRoom(t, db, q, owner, "owned", nil)
			repo := NewRentBillRepository(db)
			bill, err := repo.Create(ctx, owner, &domainrentbill.RentBill{
				RoomID: room.ID, PeriodMonth: "2026-10", Status: domainrentbill.StatusUnpaid,
				FixedItems: scenario.items,
			})
			if err != nil {
				t.Fatal(err)
			}
			assertFixedBillSnapshot(t, bill, 0, scenario.items)
			assertStored := func() {
				t.Helper()
				record, err := q.RentBill.WithContext(ctx).Where(q.RentBill.ID.Eq(bill.ID)).Take()
				if err != nil {
					t.Fatal(err)
				}
				if scenario.items == nil {
					if record.FixedItemsJSON != nil {
						t.Fatalf("legacy snapshot = %q, want SQL NULL", *record.FixedItemsJSON)
					}
				} else if record.FixedItemsJSON == nil || *record.FixedItemsJSON != "[]" {
					t.Fatalf("empty snapshot = %+v, want []", record.FixedItemsJSON)
				}
			}
			assertStored()
			bill.FixedFee, bill.TotalAmount = 3500, 3500
			bill.FixedItems = []domainrentbill.FixedItemSnapshot{{MeterItemID: 1, Code: "物业费", Amount: 3500}}
			if _, err := repo.Update(ctx, owner, bill); err != nil {
				t.Fatal(err)
			}
			bill.FixedFee, bill.TotalAmount, bill.FixedItems = 0, 0, scenario.items
			stored, err := repo.Update(ctx, owner, bill)
			if err != nil {
				t.Fatal(err)
			}
			assertFixedBillSnapshot(t, stored, 0, scenario.items)
			assertStored()
		})
	}
}

func TestRentBillRepositoryRegenerationReplacesOnlyUnpaidFixedSnapshots(t *testing.T) {
	for _, status := range []string{domainrentbill.StatusUnpaid, domainrentbill.StatusPaid, domainrentbill.StatusCancelled} {
		t.Run(status, func(t *testing.T) {
			ctx := context.Background()
			db := newTestDB(t)
			q := query.Use(db)
			owner := testAccountID("owner")
			room := createBillingTestRoom(t, db, q, owner, "owned", nil)
			repo := NewRentBillRepository(db)
			oldItems := []domainrentbill.FixedItemSnapshot{{MeterItemID: 1, Code: "物业费", Amount: 3500}}
			old := &domainrentbill.RentBill{
				RoomID: room.ID, PeriodMonth: "2026-10", Status: status,
				BaseRent: 100000, FixedFee: 3500, TotalAmount: 103500, FixedItems: oldItems,
			}
			if status == domainrentbill.StatusPaid {
				now := time.Now()
				old.PaidAt = &now
			}
			stored, err := repo.Create(ctx, owner, old)
			if err != nil {
				t.Fatal(err)
			}
			newItems := []domainrentbill.FixedItemSnapshot{{MeterItemID: 2, Code: "保洁费", Amount: 1500}}
			generated := &domainrentbill.RentBill{
				RoomID: room.ID, PeriodMonth: "2026-10", Status: domainrentbill.StatusUnpaid,
				BaseRent: 100000, FixedFee: 1500, TotalAmount: 101500, FixedItems: newItems,
			}
			for range 2 {
				result, err := repo.SaveGeneratedBills(
					ctx,
					owner,
					room.UnitID,
					[]*domainrentbill.RentBill{generated},
				)
				if err != nil {
					t.Fatal(err)
				}
				if status == domainrentbill.StatusUnpaid {
					if len(result.Saved) != 1 || len(result.Skipped) != 0 || result.Saved[0].ID != stored.ID {
						t.Fatalf("regenerated result = %+v", result)
					}
					assertFixedBillSnapshot(t, result.Saved[0], 1500, newItems)
				} else {
					if len(result.Saved) != 0 || len(result.Skipped) != 1 || result.Skipped[0].ID != stored.ID {
						t.Fatalf("closed result = %+v", result)
					}
					assertFixedBillSnapshot(t, result.Skipped[0], 3500, oldItems)
				}
			}
			if status == domainrentbill.StatusUnpaid {
				generated.FixedFee, generated.TotalAmount = 0, 100000
				generated.FixedItems = []domainrentbill.FixedItemSnapshot{}
				result, err := repo.SaveGeneratedBills(
					ctx,
					owner,
					room.UnitID,
					[]*domainrentbill.RentBill{generated},
				)
				if err != nil {
					t.Fatal(err)
				}
				assertFixedBillSnapshot(t, result.Saved[0], 0, generated.FixedItems)
			}
		})
	}
}

func assertFixedBillSnapshot(t *testing.T, bill *domainrentbill.RentBill, fee int, items []domainrentbill.FixedItemSnapshot) {
	t.Helper()
	if bill.FixedFee != fee || !reflect.DeepEqual(bill.FixedItems, items) ||
		bill.TotalAmount != bill.BaseRent+bill.MeterFee+bill.FixedFee {
		t.Fatalf("fixed bill = %+v, want fee=%d items=%+v", bill, fee, items)
	}
}
