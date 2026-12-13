package meterreading

import (
	"errors"
	"testing"
	"time"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
)

func testLease() *tenant.Tenant {
	return &tenant.Tenant{
		ID:        1,
		RoomID:    2,
		StartDate: "2026-10-15",
		EndDate:   "2027-01-14",
		Terms: []tenant.Term{{EffectiveFrom: "2026-10-15", PaymentMonths: 3, Items: []tenant.Fee{
			{ID: 7, Code: "电", Unit: "度", UnitPrice: 100, CalcType: meteritem.CalcTypeDifference},
			{ID: 8, Code: "服务费", Unit: "月", UnitPrice: 3200, CalcType: meteritem.CalcTypeFixed},
		}}},
	}
}

func point(date, kind string, value float64) Point {
	at, _ := time.Parse(time.DateOnly, date)
	return Point{Date: date, Kind: kind, ItemID: 7, Value: value, At: at, Version: 1}
}

func TestLeaseReadings(t *testing.T) {
	lease := testLease()
	start := point(lease.StartDate, Opening, 100)
	end := point("2026-12-15", Regular, 160)
	_, err := Slots(lease, []Point{start, end})
	if !errors.Is(err, ErrConfirmGap) {
		t.Fatal(err)
	}
	end.Combined = true
	slots, err := Slots(lease, []Point{start, end})
	if err != nil || len(slots) != 4 || !slots[1].Lines[0].Covered || slots[2].Total != 6000 {
		t.Fatalf("%+v %v", slots, err)
	}
	middle := point("2026-11-15", Regular, 130)
	slots, err = Slots(lease, []Point{start, middle, end})
	if err != nil || slots[1].Total != 3000 || slots[2].Total != 3000 {
		t.Fatalf("%+v %v", slots, err)
	}
	middle.Version = 2
	middle.Value = 135
	slots, err = Slots(lease, []Point{start, point("2026-11-15", Regular, 130), end, middle})
	if err != nil || slots[1].Total != 3500 || slots[2].Total != 2500 {
		t.Fatal(slots, err)
	}
	middle.Value = 161
	if _, err = Slots(
		lease,
		[]Point{start, middle, end},
	); !errors.Is(
		err,
		ErrCurrentReadingDecreased,
	) {
		t.Fatal(err)
	}
}

func TestMoveOutAndMeterReplacement(t *testing.T) {
	lease := testLease()
	lease.LastRentDate = "2026-10-24"
	lease.CheckoutDate = new("2026-10-25")
	start := point(lease.StartDate, Opening, 110)
	end := point("2026-10-25", Closing, 140)
	slots, err := Slots(lease, []Point{start, end})
	if err != nil || len(slots) != 2 || slots[1].Kind != Closing || slots[1].Total != 3000 {
		t.Fatal(slots, err)
	}
	swap := point("2026-10-20", Replacement, 120)
	swap.NewBaseline = new(5.0)
	end.Value = 15
	slots, err = Slots(lease, []Point{start, swap, end})
	if err != nil || slots[1].Total != 2000 || len(slots[1].Lines[0].Segments) != 2 {
		t.Fatal(slots, err)
	}
}

func TestMissingOpeningAndZeroReading(t *testing.T) {
	lease := testLease()
	slots, err := Slots(lease, nil)
	if err != nil || slots[0].Missing != 1 || slots[1].Missing != 1 || len(slots[0].Lines) != 1 {
		t.Fatal(slots, err)
	}
	start := point(lease.StartDate, Opening, 0)
	end := point("2026-11-15", Regular, 0)
	slots, err = Slots(lease, []Point{start, end})
	if err != nil || slots[0].Missing != 0 || slots[1].Missing != 0 || slots[1].Total != 0 {
		t.Fatal(slots, err)
	}
}

func TestRateBoundaryAndIndependentRentCutoff(t *testing.T) {
	v := testLease()
	price := v.Terms[0]
	price.EffectiveFrom = "2026-11-01"
	price.Items = append([]tenant.Fee(nil), price.Items...)
	price.Items[0].UnitPrice = 150
	v.Terms = append(v.Terms, price)
	v.CheckoutDate = new("2026-11-15")
	v.LastRentDate = "2026-11-11"
	start := point(v.StartDate, Opening, 100)
	end := point(*v.CheckoutDate, Closing, 150)
	list, err := Slots(v, []Point{start})
	if err != nil || len(list) != 3 || list[1].Kind != RateBoundary ||
		list[1].Date != "2026-11-01" ||
		list[1].Missing != 1 {
		t.Fatalf("只在调价日和交接日抄表，不按最后计租日增加抄表 %+v %v", list, err)
	}
	if _, err := Slots(v, []Point{start, end}); !errors.Is(err, ErrUnclearBoundary) {
		t.Fatal(err)
	}
	change := point("2026-11-01", RateBoundary, 120)
	list, err = Slots(v, []Point{start, change, end})
	if err != nil || list[1].Total != 0 || list[2].Total != 6500 {
		t.Fatal(list, err)
	}
}

func TestAddAndRemoveMeterDuringLease(t *testing.T) {
	v := testLease()
	next := v.Terms[0]
	next.EffectiveFrom = "2026-11-01"
	next.Items = []tenant.Fee{{ID: 12, UnitPrice: 120, CalcType: meteritem.CalcTypeDifference}}
	v.Terms = append(v.Terms, next)
	op := point(next.EffectiveFrom, Opening, 0)
	op.ItemID = 12
	m := point("2026-11-15", Regular, 10)
	m.ItemID = 12
	list, err := Slots(
		v,
		[]Point{point(v.StartDate, Opening, 100), point(next.EffectiveFrom, Regular, 120), op, m},
	)
	if err != nil {
		t.Fatal(err)
	}
	var total int
	for _, s := range list {
		total += s.Total
	}
	if total != 3200 {
		t.Fatalf("停用表和启用表应分别计费，合计 %d", total)
	}
}

func TestDelayedReadingAndMultipleReplacements(t *testing.T) {
	v := testLease()
	op := point(v.StartDate, Opening, 100)
	first := point("2026-11-15", Regular, 105)
	first.At = first.At.AddDate(0, 0, 2)
	a := point("2026-11-20", Replacement, 115)
	a.NewBaseline = new(3.0)
	b := point("2026-11-20", Replacement, 8)
	b.NewBaseline = new(0.0)
	b.At = b.At.Add(time.Hour)
	last := point("2026-12-15", Regular, 20)
	slots, err := Slots(v, []Point{op, first, a, b, last})
	if err != nil || slots[2].Total != 3500 || len(slots[2].Lines[0].Segments) != 3 {
		t.Fatal(slots, err)
	}
	if slots[2].Lines[0].PreviousDate != "2026-11-17" {
		t.Fatal(slots[2].Lines[0])
	}
}
