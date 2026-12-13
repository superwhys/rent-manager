package rentbill

import (
	"testing"
	"time"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
)

func newBook(months int) *Book {
	return &Book{Lease: &tenant.Tenant{
		ID:        19,
		RoomID:    11,
		RoomNo:    "101",
		UnitID:    1,
		Version:   1,
		Deposit:   200000,
		StartDate: "2026-01-15",
		EndDate:   "2026-07-14",
		Terms: []tenant.Term{
			{
				EffectiveFrom: "2026-01-15",
				MonthlyRent:   200000,
				PaymentMonths: months,
				Items: []tenant.Fee{
					{
						ID:        10,
						Code:      "电费",
						Unit:      "度",
						UnitPrice: 100,
						CalcType:  meteritem.CalcTypeDifference,
					},
				},
			},
		},
	}}
}

func readPoint(date string, value float64) meterreading.Point {
	at, _ := time.Parse(time.DateOnly, date)
	kind := meterreading.Regular
	if date == "2026-01-15" {
		kind = meterreading.Opening
	}
	return meterreading.Point{ItemID: 10, Version: 1, Value: value, Date: date, Kind: kind, At: at}
}

func TestBookSchedule(t *testing.T) {
	for _, tc := range []struct {
		name     string
		months   int
		expected []int
	}{
		{"押一付一", 1, []int{200000, 206000, 204000, 208000, 205000, 207000, 6000}},
		{"押一付三", 3, []int{600000, 6000, 4000, 608000, 5000, 7000, 6000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBook(tc.months)
			for idx, reading := range []float64{0, 60, 100, 180, 230, 300, 360} {
				date := time.Date(2026, time.Month(idx+1), 15, 0, 0, 0, 0, time.UTC).
					Format(time.DateOnly)
				b.Points = append(b.Points, readPoint(date, reading))
			}
			p, err := b.Plan()
			if err != nil || len(p.Groups) != 7 {
				t.Fatalf("%+v %v", p, err)
			}
			sum := 0
			for i, g := range p.Groups {
				if g.Amount != tc.expected[i] || g.Missing != 0 {
					t.Fatalf("%d %+v", i, g)
				}
				bill, err := b.Issue(g, "", time.Now())
				if err != nil {
					t.Fatal(err)
				}
				sum += bill.TotalAmount
			}
			if sum != 1236000 {
				t.Fatal(sum)
			}
			p, err = b.Plan()
			if err != nil || len(p.Groups) != 0 || len(p.Changes) > 0 {
				t.Fatalf("已开项目重复 %v %v", p, err)
			}
		})
	}
}

func TestReplacementKeepsOtherChargesUnissued(t *testing.T) {
	b := newBook(1)
	b.Points = []meterreading.Point{readPoint("2026-01-15", 100), readPoint("2026-02-15", 120)}
	plan, err := b.Plan()
	if err != nil {
		t.Fatal(err)
	}
	const day = "2026-02-15"
	bill, err := b.Issue(plan.Group(day).SelectFee("METER"), "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := b.Replacement(bill)
	if err != nil || replacement == nil || len(replacement.Lines) != 1 ||
		replacement.Lines[0].Kind != "METER" || replacement.Amount != 2000 {
		t.Fatal(replacement, err)
	}
	remaining, err := b.Plan()
	if err != nil || remaining.Group(day) == nil || remaining.Group(day).Amount != 200000 ||
		len(remaining.Group(day).Lines) != 1 || remaining.Group(day).Lines[0].Kind != "RENT" {
		t.Fatal("重新生成预览不应占用同日未开租金", remaining, err)
	}
}

func TestBookMissingReadingsDoNotHideRent(t *testing.T) {
	b := newBook(3)
	b.Points = []meterreading.Point{readPoint("2026-01-15", 100)}
	p, err := b.Plan()
	if err != nil {
		t.Fatal(err)
	}
	april := p.Group("2026-04-15")
	if april == nil || april.Amount != 600000 || april.Missing != 1 {
		t.Fatal(april)
	}
	if _, err := b.Issue(april, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	p, err = b.Plan()
	if err != nil || p.Group("2026-04-15").Missing != 1 || p.Group("2026-04-15").Amount != 0 {
		t.Fatal(p, err)
	}
	combined := readPoint("2026-04-15", 160)
	combined.Combined = true
	b.Points = append(b.Points, combined)
	p, err = b.Plan()
	if err != nil || p.Group("2026-04-15").Amount != 6000 {
		t.Fatal(p, err)
	}
	if _, err := b.Issue(p.Group("2026-04-15"), "", time.Now()); err != nil {
		t.Fatal(err)
	}
	b.Points = append(b.Points, readPoint("2026-02-15", 130))
	p, err = b.Plan()
	if err != nil || len(p.Changes) != 1 || p.Changes[0].Delta != -3000 ||
		p.Group("2026-02-15").Amount != 3000 {
		t.Fatal(p, err)
	}
}

func TestBookNoMeterNeverInventsPastRent(t *testing.T) {
	b := newBook(3)
	b.Lease.Terms[0].Items = nil
	p, err := b.Plan()
	if err != nil || len(p.Groups) != 2 || p.Group("2025-12-15") != nil ||
		p.Group("2026-03-15") != nil {
		t.Fatal(p, err)
	}
}

func TestSettledFuturePeriodDoesNotReopenWhenOnlyPresentationChanges(t *testing.T) {
	b := newBook(3)
	b.Lease.Terms[0].Items = nil
	plan, err := b.Plan()
	if err != nil {
		t.Fatal(err)
	}
	bill, err := b.Issue(plan.Groups[0], "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b.Lease.CheckoutDate = new(b.Lease.StartDate)
	b.Lease.LastRentDate = tenant.DayBefore(b.Lease.StartDate)
	plan, err = b.Plan()
	if err != nil || len(plan.Changes) != 3 {
		t.Fatal(plan, err)
	}
	if err := b.ApplyChanges(plan.Changes, "owner", "退租核减", time.Now()); err != nil {
		t.Fatal(err)
	}
	// An earlier settlement kept the old display breakdown on a fully removed charge.
	for _, item := range bill.Items {
		item.Adjustments[0].Basis.Rates = item.Original.Rates
	}
	plan, err = b.Plan()
	if err != nil || len(plan.Changes) != 0 || len(plan.Groups) != 0 {
		t.Fatalf("已退清租约又被标为待核对 %+v %v", plan, err)
	}
}

func TestFixedMonthlyChargesWithQuarterlyRentAndMonthlyUsage(t *testing.T) {
	b := newBook(3)
	b.Lease.Terms[0].Items = append(
		b.Lease.Terms[0].Items,
		tenant.Fee{ID: 11, Code: "物业", CalcType: meteritem.CalcTypeFixed, UnitPrice: 5000},
	)
	for i, reading := range []float64{0, 60, 100, 180, 230, 300, 360} {
		b.Points = append(b.Points, readPoint(b.Lease.Anniversary(i), reading))
	}
	plan, err := b.Plan()
	if err != nil || len(plan.Groups) != 7 {
		t.Fatal(plan, err)
	}
	got := 0
	for i, amount := range []int{605000, 11000, 9000, 613000, 10000, 12000, 6000} {
		g := plan.Groups[i]
		if g.Amount != amount || g.Missing != 0 {
			t.Fatalf("第%d个结算日 %+v", i+1, g)
		}
		got += g.Amount
	}
	if got != 1266000 {
		t.Fatal(got)
	}
}
