package tenant

import (
	"testing"

	domain "github.com/superwhys/rent-manager/internal/domain/tenant"
)

func TestFirstStatementAndDepositStaySeparate(t *testing.T) {
	const start = "2026-01-15"
	for _, tc := range []struct {
		name                  string
		depositMonths, amount *int
		months                int
		expected              int
	}{
		{"押一付一", new(1), nil, 1, 400000},
		{"押一付三", new(1), nil, 3, 800000},
		{"押二付三", new(2), nil, 3, 1000000},
		{"固定押金", nil, new(150000), 3, 750000},
		{"免押付二", new(0), nil, 2, 400000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deposit, err := domain.DepositAmount(200000, tc.depositMonths, tc.amount)
			if err != nil {
				t.Fatal(err)
			}
			v := &domain.Tenant{
				MonthlyRent: 200000,
				Deposit:     deposit,
				StartDate:   start,
				EndDate:     "2027-01-14",
				Terms: []domain.Term{
					{EffectiveFrom: start, MonthlyRent: 200000, PaymentMonths: tc.months},
				},
			}
			preview, err := previewCalendar(v, start)
			if err != nil || preview.FirstTotal != tc.expected ||
				preview.FirstTotal-preview.DepositAmount != 200000*tc.months {
				t.Fatal(err, preview)
			}
		})
	}
}
