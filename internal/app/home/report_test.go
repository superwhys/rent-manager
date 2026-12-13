package home

import (
	"errors"
	"testing"
	"time"

	appcore "github.com/superwhys/rent-manager/internal/app"
	domainrbac "github.com/superwhys/rent-manager/internal/domain/rbac"
	domainrentbill "github.com/superwhys/rent-manager/internal/domain/rentbill"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domainunit "github.com/superwhys/rent-manager/internal/domain/unit"
)

func TestReportConfirmationMonthUsesShanghaiTime(t *testing.T) {
	b := testHomeBook()
	b.Bills = []*domainrentbill.RentBill{{ID: 1, PeriodMonth: "2026-05", TotalAmount: 8000, Settled: 8000, Status: domainrentbill.StatusPaid}}
	for i, timestamp := range []string{"2026-05-31T15:59:59Z", "2026-05-31T16:00:00Z"} {
		at, err := time.Parse(time.RFC3339, timestamp)
		if err != nil {
			t.Fatal(err)
		}
		b.Payments = append(b.Payments, &domainrentbill.Payment{ID: i + 1, Kind: domainrentbill.Receipt, OccurredAt: at,
			Allocations: []domainrentbill.Allocation{{BillID: 1, Amount: 4000}, {Amount: 1000}}})
	}
	r := newReport(fixedHomeNow)
	r.addBook(b, visibility{tenants: true, bills: true})
	may, june := r.Months[10], r.Months[11]
	if may.Received != 8000 || june.Received != 0 || may.NetIncome != 4000 || june.NetIncome != 4000 || may.DepositIn != 1000 || june.DepositIn != 1000 {
		t.Fatal(may, june)
	}
}

func TestReportUsesBillingMonthAndSkipsCancelled(t *testing.T) {
	t.Parallel()
	ctx := appcore.SetAccountIDToContext(t.Context(), testAccountID10)
	rbac := &fakeHomeRbacService{}
	s := newHomeTestService(
		[]*domainunit.Unit{{ID: 7, AccountID: testAccountID20}},
		[]*domainroom.Room{{ID: 1, UnitID: 7}},
		nil,
		[]*domainrentbill.RentBill{
			{
				RoomID:      1,
				PeriodMonth: "2025-07",
				Status:      "PAID",
				TotalAmount: 2500,
				BaseRent:    2000,
				MeterFee:    300,
				FixedFee:    200,
			},
			{RoomID: 1, PeriodMonth: "2025-06", Status: "PAID", TotalAmount: 10000},
			{
				RoomID:      1,
				PeriodMonth: "2026-06",
				Status:      "UNPAID",
				TotalAmount: 6000,
				BaseRent:    6000,
			},
			{
				RoomID:      1,
				PeriodMonth: "2026-06",
				Status:      "CANCELLED",
				TotalAmount: 8000,
				BaseRent:    8000,
			},
		},
		rbac,
	)
	query := &ReportQuery{UnitID: 7, PeriodMonth: "2026-06"}
	r, err := s.GetReport(ctx, query)
	if err != nil || len(r.Months) != 12 || r.UnitCount != 1 {
		t.Fatalf("report=%+v, %v", r, err)
	}
	first, last := r.Months[0], r.Months[11]
	if first.PeriodMonth != "2025-07" || first.Received != 2500 || first.FixedFee != 200 ||
		first.MeterFee != 300 ||
		first.BaseRent != 2000 ||
		first.PaidCount != 1 ||
		last.Unpaid != 6000 ||
		last.UnpaidCount != 1 ||
		last.BaseRent != 6000 ||
		last.Received != 0 {
		t.Fatalf("report=%+v", r)
	}
	rbac.denied = map[string]error{domainrbac.PermissionRentBillView: domainrbac.ErrForbidden}
	if _, err := s.GetReport(ctx, query); !errors.Is(err, domainrbac.ErrForbidden) {
		t.Fatal(err)
	}
	r, err = s.GetReport(ctx, &ReportQuery{})
	if err != nil || r.UnitCount != 0 || r.Months[0].Received != 0 {
		t.Fatalf("restricted report=%+v, %v", r, err)
	}
	if _, err := s.GetReport(
		ctx,
		&ReportQuery{PeriodMonth: "2026-13"},
	); !errors.Is(
		err,
		domainrentbill.ErrInvalidPeriodMonth,
	) {
		t.Fatal(err)
	}
}
