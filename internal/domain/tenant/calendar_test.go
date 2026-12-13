package tenant

import (
	"errors"
	"slices"
	"testing"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
)

func TestBillingCalendar(t *testing.T) {
	for _, tc := range []struct {
		name, start, end string
		every            int
		want             []string
	}{
		{"月末恢复", "2027-01-31", "2027-06-29", 3, []string{"2027-01-31", "2027-02-28", "2027-03-31", "2027-04-30", "2027-05-31"}},
		{"闰年", "2028-01-30", "2028-04-29", 1, []string{"2028-01-30", "2028-02-29", "2028-03-30"}},
		{"跨年", "2026-11-15", "2027-02-14", 2, []string{"2026-11-15", "2026-12-15", "2027-01-15"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := calendarLease(tc.start, tc.end, tc.every, 200000)
			plan, err := v.Calendar()
			if err != nil {
				t.Fatal(err)
			}
			var dates []string
			for i, m := range plan {
				dates = append(dates, m.Start)
				if m.Charges[0].Amount != 200000 || m.Charges[0].DueDate != tc.want[i-i%tc.every] {
					t.Fatalf("第%d期 %+v", i, m)
				}
			}
			if !slices.Equal(dates, tc.want) {
				t.Fatalf("得到 %v, 期望 %v", dates, tc.want)
			}
		})
	}
}

func calendarLease(start, end string, every, rent int) *Tenant {
	return &Tenant{
		StartDate:   start,
		EndDate:     end,
		MonthlyRent: rent,
		Terms:       []Term{{EffectiveFrom: start, MonthlyRent: rent, PaymentMonths: every}},
	}
}

func TestCalendarRentAndFixedCharge(t *testing.T) {
	for _, tc := range []struct {
		name  string
		every int
		want  []int
	}{
		{"押一付一", 1, []int{205000, 205000, 205000, 205000, 205000, 205000}},
		{"押一付三", 3, []int{605000, 5000, 5000, 605000, 5000, 5000}},
		{"押一付半年", 6, []int{1205000, 5000, 5000, 5000, 5000, 5000}},
		{"年付截短", 12, []int{1205000, 5000, 5000, 5000, 5000, 5000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := calendarLease("2026-01-15", "2026-07-14", tc.every, 200000)
			v.Terms[0].Items = []Fee{
				{ID: 1, Code: "服务费", CalcType: meteritem.CalcTypeFixed, UnitPrice: 5000},
			}
			months, err := v.Calendar()
			if err != nil {
				t.Fatal(err)
			}
			due := map[string]int{}
			for _, m := range months {
				for _, c := range m.Charges {
					due[c.DueDate] += c.Amount
				}
			}
			if len(months) != 6 || len(due) != 6 {
				t.Fatal(due)
			}
			for i, amount := range tc.want {
				if due[months[i].Start] != amount {
					t.Fatal(due)
				}
			}
		})
	}
}

func TestCalendarRenewalAndCheckout(t *testing.T) {
	v := calendarLease("2026-11-15", "2026-12-31", 3, 310000)
	totals := func() map[string]int {
		months, err := v.Calendar()
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int{}
		for _, m := range months {
			for _, c := range m.Charges {
				got[c.DueDate] += c.Amount
			}
		}
		return got
	}
	if got := totals(); got["2026-11-15"] != 480000 {
		t.Fatal(got)
	}
	if err := v.Extend("2027-05-14", 341000, "2027-01-01", 3, "2026-12-13"); err != nil {
		t.Fatal(err)
	}
	if v.TermAt("2026-12-30").MonthlyRent != 310000 ||
		v.TermAt("2027-01-01").MonthlyRent != 341000 {
		t.Fatal(v.Terms)
	}
	if got := totals(); got["2026-11-15"] != 480000 || got["2027-01-01"] != 495000 ||
		got["2027-02-15"] != 1023000 ||
		len(got) != 3 {
		t.Fatal(got)
	}
	v.LastRentDate = "2026-12-24"
	v.CheckoutDate = new("2026-12-25")
	if got := totals(); got["2026-11-15"] != 410000 || len(got) != 1 {
		t.Fatal(got)
	}
}

func TestCalendarMidMonthPriceChange(t *testing.T) {
	v := calendarLease("2026-12-15", "2027-01-14", 1, 200000)
	v.Terms = append(
		v.Terms,
		Term{EffectiveFrom: "2027-01-01", MonthlyRent: 220000, PaymentMonths: 1},
	)
	months, err := v.Calendar()
	if err != nil || len(months) != 1 || months[0].Charges[0].Amount != 209032 {
		t.Fatalf("%+v, %v", months, err)
	}
}

func TestDepositAmount(t *testing.T) {
	for _, tc := range []struct {
		name           string
		months, amount *int
		rent, want     int
		invalid        bool
	}{
		{"免押", new(0), nil, 200000, 0, false},
		{"押二", new(2), nil, 200000, 400000, false},
		{"固定金额", nil, new(150000), 200000, 150000, false},
		{"冲突", new(1), new(0), 200000, 0, true},
		{"负数", new(-1), nil, 200000, 0, true},
		{"越界", new(3), nil, 1 << 52, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DepositAmount(tc.rent, tc.months, tc.amount)
			if tc.invalid {
				if !errors.Is(err, ErrAmount) {
					t.Fatal(err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("%d %v", got, err)
			}
		})
	}
}

func TestRenewalSplitDoesNotDoubleRoundHalfCents(t *testing.T) {
	v := calendarLease("2026-11-01", "2026-11-15", 3, 200001)
	v.Terms[0].Items = []Fee{
		{ID: 5, Code: "物业", CalcType: meteritem.CalcTypeFixed, UnitPrice: 5001},
	}
	if err := v.Extend("2027-01-31", 200001, "2026-11-16", 3, "2026-11-05"); err != nil {
		t.Fatal(err)
	}
	months, err := v.Calendar()
	if err != nil {
		t.Fatal(err)
	}
	var rent, fixed int
	for _, line := range months[0].Charges {
		if line.Kind == "RENT" {
			rent += line.Amount
		} else {
			fixed += line.Amount
		}
	}
	if rent != 200001 || fixed != 5001 {
		t.Fatalf("分段合计为 %d %d", rent, fixed)
	}
}

func TestPaymentPeriodChangesAtNextFullGroup(t *testing.T) {
	v := calendarLease("2026-11-15", "2026-12-31", 3, 310000)
	if err := v.Extend("2027-05-14", 310000, "", 1, "2026-12-13"); err != nil {
		t.Fatal(err)
	}
	months, err := v.Calendar()
	if err != nil {
		t.Fatal(err)
	}
	for index, due := range []string{"2026-11-15", "2026-11-15", "2027-01-01", "2027-02-15", "2027-03-15", "2027-04-15"} {
		if months[index].Charges[0].DueDate != due {
			t.Errorf("第%d月付款日期=%s，期望 %s", index, months[index].Charges[0].DueDate, due)
		}
	}
}

func TestRentAndMeterSchedulesAreIndependent(t *testing.T) {
	for _, tc := range []struct {
		months int
		next   string
	}{{2, "2026-03-15"}, {6, "2026-07-15"}, {12, "2027-01-15"}} {
		v := calendarLease("2026-01-15", "2028-01-14", tc.months, 200000)
		v.Terms[0].Items = []Fee{{ID: 1, CalcType: meteritem.CalcTypeDifference}}
		rent, read := v.NextDates("2026-01-16")
		if rent != tc.next || read != "2026-02-15" {
			t.Fatalf("付%d 房租 %s 水电 %s", tc.months, rent, read)
		}
	}
	for _, start := range []string{"2027-01-29", "2027-01-30", "2027-01-31", "2028-01-29", "2028-01-30", "2028-01-31"} {
		v := calendarLease(start, "2028-08-31", 3, 1)
		want := "2027-02-28"
		if start[:4] == "2028" {
			want = "2028-02-29"
		}
		if v.Anniversary(1) != want || v.Anniversary(2) != start[:4]+"-03-"+start[8:] {
			t.Fatalf("月底漂移 %s", start)
		}
	}
	v := calendarLease("2027-01-31", "2027-11-30", 3, 200000)
	rows, err := v.Calendar()
	if err != nil || rows[3].Charges[0].DueDate != "2027-04-30" ||
		rows[6].Charges[0].DueDate != "2027-07-31" {
		t.Fatal(rows, err)
	}
}

func TestIndependentPriceAndPaymentTerms(t *testing.T) {
	v := calendarLease("2026-12-15", "2027-12-14", 3, 200000)
	v.Deposit = 400000
	if err := v.AdjustTerms("2027-01-01", 220000, 1, 2, "续住调价"); err != nil {
		t.Fatal(err)
	}
	rows, err := v.Calendar()
	if err != nil || rows[0].Charges[0].Amount != 209032 || v.EndDate != "2027-12-14" ||
		v.Deposit != 400000 ||
		len(v.Renewals) != 0 {
		t.Fatal(v, err)
	}
	if v.PaymentMonthsAt("2027-01-10") != 3 || v.PaymentMonthsAt("2027-03-15") != 1 ||
		rows[2].Charges[0].DueDate != "2026-12-15" ||
		rows[4].Charges[0].DueDate != "2027-04-15" {
		t.Fatal(rows)
	}
}

func TestSupplementAnExpiredLeaseUpToHandover(t *testing.T) {
	v := calendarLease("2026-11-15", "2026-11-30", 3, 300000)
	if err := v.Extend("2026-12-10", 330000, "", 3, "2026-12-13"); err != nil {
		t.Fatal(err)
	}
	months, err := v.Calendar()
	if err != nil || len(months) != 1 {
		t.Fatal(err, months)
	}
	lines := months[0].Charges
	if len(lines) != 2 || lines[0].Amount != 160000 || lines[1].Amount != 110000 ||
		lines[1].DueDate != "2026-12-01" {
		t.Fatal(lines)
	}
}
