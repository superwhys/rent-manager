package rentbill

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	appcore "github.com/superwhys/rent-manager/internal/app"
	domainmeteritem "github.com/superwhys/rent-manager/internal/domain/meteritem"
	domainmeterreading "github.com/superwhys/rent-manager/internal/domain/meterreading"
	domainrentbill "github.com/superwhys/rent-manager/internal/domain/rentbill"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domainunit "github.com/superwhys/rent-manager/internal/domain/unit"
)

func TestGenerateRoomRentBillWithOnlyFixedItemsNeedsNoReadings(t *testing.T) {
	room := &domainroom.Room{ID: 11, UnitID: 7, Price: 100000, MeterItems: []*domainmeteritem.MeterItem{
		{ID: 1, Code: "物业费", Unit: "月", UnitPrice: 3500, CalcType: domainmeteritem.CalcTypeFixed},
		{ID: 2, Code: "免费服务", Unit: "月", UnitPrice: 0, CalcType: domainmeteritem.CalcTypeFixed},
	}}
	service := newTestService(&fakeRentBillRepo{}, []*domainroom.Room{room},
		[]*domainunit.Unit{{ID: 7, AccountID: testAccountID20}}, nil, &fakeRbacService{})
	readings := service.meterReadingRepo.(*fakeMeterReadingRepo)
	readings.listErr = errors.New("fixed items must not query meter readings")
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
	result, err := service.GenerateRoomRentBill(ctx,
		&GenerateRoomRentBillCommand{RoomID: 11, PeriodMonth: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	bill := result.Saved[0]
	want := []domainrentbill.FixedItemSnapshot{
		{MeterItemID: 1, Code: "物业费", Amount: 3500},
		{MeterItemID: 2, Code: "免费服务", Amount: 0},
	}
	if bill.FixedFee != 3500 || bill.MeterFee != 0 || bill.TotalAmount != 103500 ||
		!reflect.DeepEqual(bill.FixedItems, want) || bill.MeterReadings == nil ||
		len(bill.MeterReadings) != 0 || readings.listCalls != 0 {
		t.Fatalf("fixed-only bill = %+v, reading calls = %d", bill, readings.listCalls)
	}
}

func TestGenerateRoomRentBillSeparatesFixedAndMeasuredCharges(t *testing.T) {
	usage := 3.0
	room := &domainroom.Room{ID: 11, UnitID: 7, Price: 100000, MeterItems: []*domainmeteritem.MeterItem{
		{ID: 1, Code: "物业费", Unit: "月", UnitPrice: 3500, CalcType: domainmeteritem.CalcTypeFixed},
		{ID: 2, Code: "水费", Unit: "吨", UnitPrice: 200, CalcType: domainmeteritem.CalcTypeDifference},
	}}
	repo := &fakeRentBillRepo{}
	service := newTestService(repo, []*domainroom.Room{room},
		[]*domainunit.Unit{{ID: 7, AccountID: testAccountID20}}, nil, &fakeRbacService{})
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
	cmd := &GenerateRoomRentBillCommand{RoomID: 11, PeriodMonth: "2026-10"}
	if _, err := service.GenerateRoomRentBill(ctx, cmd); !errors.Is(err, domainrentbill.ErrMeterReadingMissing) {
		t.Fatalf("missing measured reading error = %v", err)
	}
	if len(repo.saved) != 0 {
		t.Fatal("bill with missing measured reading was saved")
	}
	service.meterReadingRepo.(*fakeMeterReadingRepo).listByRoomPeriod = map[string][]*domainmeterreading.MeterReading{
		meterReadingKey(11, "2026-10"): {
			{ID: 21, RoomID: 11, MeterItemID: 2, PeriodMonth: "2026-10", UsageAmount: &usage},
		},
	}
	result, err := service.GenerateRoomRentBill(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	bill := result.Saved[0]
	if bill.FixedFee != 3500 || bill.MeterFee != 600 || bill.TotalAmount != 104100 ||
		len(bill.FixedItems) != 1 || bill.FixedItems[0].MeterItemID != 1 ||
		len(bill.MeterReadings) != 1 || bill.MeterReadings[0].MeterItem.ID != 2 {
		t.Fatalf("mixed bill = %+v", bill)
	}
}

func TestFixedBillSnapshotSurvivesDefinitionChangesAndStatusUpdates(t *testing.T) {
	item := &domainmeteritem.MeterItem{ID: 1, Code: "物业费", Unit: "月", UnitPrice: 3500, CalcType: domainmeteritem.CalcTypeFixed}
	room := &domainroom.Room{ID: 11, UnitID: 7, Price: 100000, MeterItems: []*domainmeteritem.MeterItem{item}}
	repo := &fakeRentBillRepo{byID: make(map[int]*domainrentbill.RentBill)}
	service := newTestService(repo, []*domainroom.Room{room},
		[]*domainunit.Unit{{ID: 7, AccountID: testAccountID20}}, nil, &fakeRbacService{})
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
	result, err := service.GenerateRoomRentBill(ctx,
		&GenerateRoomRentBillCommand{RoomID: 11, PeriodMonth: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	bill := result.Saved[0]
	repo.byID[bill.ID] = bill
	item.Code, item.UnitPrice = "新物业费", 5000
	room.MeterItems = nil
	stored, err := service.GetRentBill(ctx, bill.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []domainrentbill.FixedItemSnapshot{{MeterItemID: 1, Code: "物业费", Amount: 3500}}
	if stored.FixedFee != 3500 || !reflect.DeepEqual(stored.FixedItems, want) {
		t.Fatalf("definition edits changed snapshot = %+v", stored)
	}
	paidAt := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	paid, err := service.MarkRentBillPaid(ctx, &MarkRentBillPaidCommand{RentBillID: bill.ID, PaidAt: &paidAt})
	if err != nil || paid.FixedFee != 3500 || paid.TotalAmount != 103500 ||
		!reflect.DeepEqual(paid.FixedItems, want) || paid.Status != domainrentbill.StatusPaid {
		t.Fatalf("paid snapshot = %+v, %v", paid, err)
	}
}

func TestGenerateRoomRentBillRecalculatesFixedItemsWithoutAccumulating(t *testing.T) {
	item := &domainmeteritem.MeterItem{ID: 1, Code: "物业费", Unit: "月", UnitPrice: 3500, CalcType: domainmeteritem.CalcTypeFixed}
	room := &domainroom.Room{ID: 11, UnitID: 7, Price: 100000, MeterItems: []*domainmeteritem.MeterItem{item}}
	repo := &fakeRentBillRepo{byRoomPeriod: make(map[string]*domainrentbill.RentBill)}
	service := newTestService(repo, []*domainroom.Room{room},
		[]*domainunit.Unit{{ID: 7, AccountID: testAccountID20}}, nil, &fakeRbacService{})
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
	cmd := &GenerateRoomRentBillCommand{RoomID: 11, PeriodMonth: "2026-10"}
	for _, amount := range []float64{3500, 5000, 5000} {
		item.UnitPrice = amount
		result, err := service.GenerateRoomRentBill(ctx, cmd)
		if err != nil {
			t.Fatal(err)
		}
		bill := result.Saved[0]
		if bill.FixedFee != int(amount) || bill.TotalAmount != 100000+int(amount) ||
			len(bill.FixedItems) != 1 || bill.FixedItems[0].Amount != int(amount) {
			t.Fatalf("regenerated fixed bill = %+v, want fixed fee %v", bill, amount)
		}
		repo.byRoomPeriod[rentBillKey(11, "2026-10")] = bill
	}
	room.MeterItems = nil
	result, err := service.GenerateRoomRentBill(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	bill := result.Saved[0]
	if bill.FixedFee != 0 || bill.TotalAmount != 100000 || bill.FixedItems == nil || len(bill.FixedItems) != 0 {
		t.Fatalf("removed fixed item remained on bill = %+v", bill)
	}
}

func TestGenerateRoomRentBillRejectsUnsafeFixedTotal(t *testing.T) {
	room := &domainroom.Room{ID: 11, UnitID: 7, MeterItems: []*domainmeteritem.MeterItem{
		{ID: 1, Code: "物业费", UnitPrice: domainmeteritem.MaxFixedAmount, CalcType: domainmeteritem.CalcTypeFixed},
		{ID: 2, Code: "保洁费", UnitPrice: 1, CalcType: domainmeteritem.CalcTypeFixed},
	}}
	repo := &fakeRentBillRepo{}
	service := newTestService(repo, []*domainroom.Room{room},
		[]*domainunit.Unit{{ID: 7, AccountID: testAccountID20}}, nil, &fakeRbacService{})
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
	_, err := service.GenerateRoomRentBill(ctx,
		&GenerateRoomRentBillCommand{RoomID: 11, PeriodMonth: "2026-10"})
	if !errors.Is(err, domainrentbill.ErrInvalidFixedFee) || len(repo.saved) != 0 {
		t.Fatalf("unsafe fixed total error = %v, saved = %+v", err, repo.saved)
	}
}

func TestFixedBillDetailPreservesSnapshotContract(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		items []domainrentbill.FixedItemSnapshot
		want  string
	}{
		{name: "legacy", items: nil, want: "null"},
		{name: "no fixed items", items: []domainrentbill.FixedItemSnapshot{}, want: "[]"},
		{name: "zero fee", items: []domainrentbill.FixedItemSnapshot{{MeterItemID: 1, Code: "物业费", Amount: 0}},
			want: `[{"meter_item_id":1,"code":"物业费","amount":0}]`},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			bill := &domainrentbill.RentBill{FixedItems: scenario.items}
			data, err := json.Marshal(ToRentBillDetailResponse(bill))
			if err != nil {
				t.Fatal(err)
			}
			var detail map[string]json.RawMessage
			if err := json.Unmarshal(data, &detail); err != nil {
				t.Fatal(err)
			}
			if string(detail["fixed_items"]) != scenario.want || string(detail["fixed_fee"]) != "0" {
				t.Fatalf("fixed detail = %s", data)
			}
			data, err = json.Marshal(ToRentBillResponse(bill))
			if err != nil {
				t.Fatal(err)
			}
			var summary map[string]json.RawMessage
			if err := json.Unmarshal(data, &summary); err != nil {
				t.Fatal(err)
			}
			if _, exists := summary["fixed_items"]; exists || string(summary["fixed_fee"]) != "0" {
				t.Fatalf("fixed summary = %s", data)
			}
		})
	}
}
