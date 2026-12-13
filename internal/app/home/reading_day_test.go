package home

import (
	"testing"

	"github.com/superwhys/rent-manager/internal/app"
	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/domain/unit"
)

func testHomeBook() *rentbill.Book {
	return &rentbill.Book{
		Lease: &tenant.Tenant{
			ID:        8,
			RoomID:    9,
			UnitID:    1,
			StartDate: "2026-04-15",
			EndDate:   "2027-04-14",
			Terms: []tenant.Term{
				{EffectiveFrom: "2026-04-15", PaymentMonths: 3, MonthlyRent: 200000},
			},
		},
	}
}

func TestMeterReadingTasksFollowLease(t *testing.T) {
	for _, tc := range []struct {
		name, day string
		want      int
	}{
		{"已付三个月房租仍有每月水电", "2026-05-15", 1},
		{"本月抄表日", "2026-06-15", 1},
		{"起租前不记缺失", "2026-03-15", 0},
		{"不跟随统一房源日", "2026-06-01", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := testHomeBook()
			b.Lease.Terms[0].Items = []tenant.Fee{
				{ID: 20, CalcType: meteritem.CalcTypeDirect, Code: "用量"},
			}
			p, _ := b.Plan()
			initial, err := b.Issue(p.Group("2026-04-15"), "", fixedHomeNow)
			if err != nil {
				t.Fatal(err)
			}
			initial.Settled = initial.TotalAmount
			initial.Status = rentbill.StatusPaid
			s := newHomeTestService(
				[]*unit.Unit{
					{
						ID:        1,
						AccountID: testAccountID10,
						Config:    unit.UnitConfig{MeterReadingDay: 1},
					},
				},
				nil,
				[]*rentbill.Book{b},
				nil,
				&fakeHomeRbacService{},
			)
			ctx := app.SetAccountIDToContext(t.Context(), testAccountID10)
			result, err := s.GetTasks(ctx, &TasksQuery{From: tc.day, To: tc.day, Kind: "read"})
			if err != nil || result.Total != tc.want {
				t.Fatal(result, err)
			}
		})
	}
}

func TestMissingOpeningAfterCheckInOnlyNeedsReading(t *testing.T) {
	b := testHomeBook()
	b.Lease.Terms[0].Items = []tenant.Fee{{ID: 20, CalcType: meteritem.CalcTypeDifference, Code: "电"}}
	if err := b.IssueFirstBill(tenant.SaveOptions{FirstTotal: 600000}, fixedHomeNow); err != nil {
		t.Fatal(err)
	}
	s := newHomeTestService([]*unit.Unit{{ID: 1, AccountID: testAccountID10}}, nil, []*rentbill.Book{b}, nil, &fakeHomeRbacService{})
	ctx := app.SetAccountIDToContext(t.Context(), testAccountID10)
	query := &TasksQuery{Kind: "unissued", From: b.Lease.StartDate, To: b.Lease.StartDate}
	page, err := s.GetTasks(ctx, query)
	if err != nil || page.Total != 0 || page.Unissued != 0 {
		t.Fatal("表底被列为待开账单", page, err)
	}
	query.Kind = "read"
	page, err = s.GetTasks(ctx, query)
	if err != nil || page.Total != 1 || page.Rows[0].Missing != 1 || page.Rows[0].Amount != nil {
		t.Fatal(page, err)
	}
}

func TestMissingHistoricalRentWithoutReading(t *testing.T) {
	b := testHomeBook()
	s := newHomeTestService(
		[]*unit.Unit{{ID: 1, AccountID: testAccountID10}},
		nil,
		[]*rentbill.Book{b},
		nil,
		&fakeHomeRbacService{},
	)
	ctx := app.SetAccountIDToContext(t.Context(), testAccountID10)
	tasks, err := s.GetTasks(ctx, &TasksQuery{Kind: "issue"})
	if err != nil || tasks.Total != 1 || tasks.Rows[0].Date != "2026-04-15" ||
		*tasks.Rows[0].Amount != 600000 {
		t.Fatal(tasks, err)
	}
}

func TestExpiredLeaseStillHasCollectionTasks(t *testing.T) {
	b := testHomeBook()
	b.Lease.EndDate = "2026-05-14"
	b.Lease.CheckoutDate = new("2026-05-15")
	b.Lease.LastRentDate = b.Lease.EndDate
	b.Bills = []*rentbill.RentBill{
		{
			ID:            1,
			PeriodMonth:   "2026-04",
			ScheduledDate: "2026-04-15",
			DueDate:       "2026-04-15",
			NotifiedDate:  "2026-04-15",
			Status:        rentbill.StatusUnpaid,
			TotalAmount:   10000,
		},
	}
	s := newHomeTestService(
		[]*unit.Unit{{ID: 1, AccountID: testAccountID10}},
		nil,
		[]*rentbill.Book{b},
		nil,
		&fakeHomeRbacService{},
	)
	ctx := app.SetAccountIDToContext(t.Context(), testAccountID10)
	tasks, err := s.GetTasks(ctx, &TasksQuery{Kind: "collect"})
	if err != nil || tasks.Total != 1 || !tasks.Rows[0].Archived || tasks.Outstanding != 10000 {
		t.Fatal(tasks, err)
	}
}
