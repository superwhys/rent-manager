package home

import (
	"context"
	"testing"
	"time"

	appcore "github.com/superwhys/rent-manager/internal/app"
	domainmeteritem "github.com/superwhys/rent-manager/internal/domain/meteritem"
	domainrbac "github.com/superwhys/rent-manager/internal/domain/rbac"
	domainrentbill "github.com/superwhys/rent-manager/internal/domain/rentbill"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	domainunit "github.com/superwhys/rent-manager/internal/domain/unit"
)

const (
	testAccountID10 = "000000000000000000000000000000000000000000000000000000000000000a"
	testAccountID20 = "0000000000000000000000000000000000000000000000000000000000000014"
	testAccountID30 = "000000000000000000000000000000000000000000000000000000000000001e"
)

var fixedHomeNow = time.Date(2026, time.June, 20, 9, 0, 0, 0, time.UTC)

type fakeBooks struct {
	domainrentbill.BookRepository
	rows []*domainrentbill.Book
}

func (r fakeBooks) List(
	ctx context.Context,
	scope domainrentbill.Scope,
) ([]*domainrentbill.Book, error) {
	var result []*domainrentbill.Book
	for _, b := range r.rows {
		if b.Lease.UnitID == scope.UnitID {
			result = append(result, b)
		}
	}
	return result, nil
}

func newHomeTestService(
	units []*domainunit.Unit,
	rooms []*domainroom.Room,
	entries []*domainrentbill.Book,
	bills []*domainrentbill.RentBill,
	rbac domainrbac.IRbacService,
) *Service {
	if entries == nil {
		for _, room := range rooms {
			lease := &tenant.Tenant{
				UnitID:    room.UnitID,
				ID:        room.ID,
				RoomID:    room.ID,
				RoomNo:    room.RoomNo,
				StartDate: "2026-06-01",
				EndDate:   "2027-05-31",
			}
			term := tenant.Term{
				EffectiveFrom: lease.StartDate,
				PaymentMonths: 3,
				MonthlyRent:   120000,
			}
			for _, item := range room.MeterItems {
				term.Items = append(
					term.Items,
					tenant.Fee{
						ID:       item.ID,
						Code:     "电费",
						CalcType: domainmeteritem.CalcTypeDifference,
					},
				)
			}
			lease.Terms = []tenant.Term{term}
			b := &domainrentbill.Book{Lease: lease}
			for _, v := range bills {
				if v.RoomID != room.ID {
					continue
				}
				v.DueDate = v.PeriodMonth + "-01"
				v.ScheduledDate = v.DueDate
				if v.Status == domainrentbill.StatusPaid {
					v.Settled = v.TotalAmount
					at, _ := time.Parse(time.DateOnly, v.ScheduledDate)
					b.Payments = append(
						b.Payments,
						&domainrentbill.Payment{
							ID:         v.ID,
							Kind:       domainrentbill.Receipt,
							OccurredAt: at,
							Allocations: []domainrentbill.Allocation{
								{BillID: 1, Amount: v.Settled},
							},
						},
					)
				}
				b.Bills = append(b.Bills, v)
			}
			entries = append(entries, b)
		}
	}
	return &Service{
		unitRepo:    &fakeHomeUnitRepo{units: units},
		roomRepo:    &fakeHomeRoomRepo{rooms: rooms},
		books:       fakeBooks{rows: entries},
		rbacService: rbac,
		now:         func() time.Time { return fixedHomeNow },
	}
}

type fakeHomeUnitRepo struct {
	domainunit.Repository
	units []*domainunit.Unit
}

func (r *fakeHomeUnitRepo) List(context.Context, domainunit.ListQuery) ([]*domainunit.Unit, error) {
	return r.units, nil
}

type fakeHomeRoomRepo struct {
	domainroom.Repository
	rooms []*domainroom.Room
}

func (r *fakeHomeRoomRepo) List(
	ctx context.Context,
	accountID string,
	query domainroom.ListQuery,
) ([]*domainroom.Room, error) {
	rooms := make([]*domainroom.Room, 0, len(r.rooms))
	for _, room := range r.rooms {
		if room == nil || room.UnitID != query.UnitID {
			continue
		}
		if query.IsActive != nil && room.IsActive != *query.IsActive {
			continue
		}
		rooms = append(rooms, room)
	}
	return rooms, nil
}

func (r *fakeHomeRoomRepo) Count(
	ctx context.Context,
	accountID string,
	query domainroom.ListQuery,
) (int, error) {
	rooms, err := r.List(ctx, accountID, query)
	return len(rooms), err
}

type fakeHomeRbacService struct {
	denied map[string]error
}

func (s *fakeHomeRbacService) RequireUnitPermission(
	ctx context.Context,
	accountID string,
	unitID int,
	permissionCode string,
) error {
	if s.denied == nil {
		return nil
	}
	if err := s.denied[permissionCode]; err != nil {
		return err
	}
	return nil
}

func TestCashAndBillingPeriodAreSeparate(t *testing.T) {
	b := testHomeBook()
	b.Bills = []*domainrentbill.RentBill{
		{
			ID:            3,
			PeriodMonth:   "2026-05",
			ScheduledDate: "2026-05-15",
			TotalAmount:   220000,
			Settled:       220000,
			Status:        domainrentbill.StatusPaid,
		},
	}
	for _, p := range []struct {
		kind          string
		month         time.Month
		bill, deposit int
	}{
		{domainrentbill.Receipt, 5, 100000, 200000},
		{domainrentbill.Receipt, 6, 50000, 0},
		{domainrentbill.Offset, 6, 70000, -70000},
		{domainrentbill.Deduction, 6, 0, -10000},
		{domainrentbill.DepositReturn, 6, 0, -120000},
	} {
		b.Payments = append(
			b.Payments,
			&domainrentbill.Payment{
				ID:         len(b.Payments) + 1,
				Kind:       p.kind,
				OccurredAt: time.Date(2026, p.month, 15, 8, 0, 0, 0, homeLocation),
				Allocations: []domainrentbill.Allocation{
					{BillID: 3, Amount: p.bill},
					{Amount: p.deposit},
				},
			},
		)
	}
	r := newReport(fixedHomeNow)
	r.addBook(b, visibility{bills: true, tenants: true})
	if r.Months[10].Received != 220000 || r.Months[10].NetIncome != 100000 ||
		r.Months[11].NetIncome != 50000 || r.Months[11].DepositOut != 120000 ||
		r.Months[10].DepositIn != 200000 || r.Months[10].Unpaid != 0 {
		t.Fatal(r)
	}
	hidden := newReport(fixedHomeNow)
	hidden.addBook(b, visibility{bills: true})
	if hidden.Months[10].DepositIn != 0 || hidden.Months[11].DepositOut != 0 || hidden.Months[11].NetIncome != 50000 {
		t.Fatal(hidden)
	}
}

func TestOutstandingIncludesAllMonthsAndUnnotifiedBills(t *testing.T) {
	b := testHomeBook()
	for i := 1; i <= 12; i++ {
		b.Bills = append(b.Bills, &domainrentbill.RentBill{
			ID: i, PeriodMonth: "2026-06", ScheduledDate: "2026-06-15", DueDate: "2026-06-17",
			NotifiedDate: "2026-06-15", FollowUpDate: "2026-06-20",
			TotalAmount: 50000, Settled: 30000, Status: domainrentbill.StatusUnpaid,
		})
	}
	b.Bills[0].ScheduledDate, b.Bills[0].PeriodMonth, b.Bills[0].NotifiedDate = "2024-02-15", "2024-02", ""
	b.Bills = append(b.Bills, &domainrentbill.RentBill{ID: 13, ScheduledDate: "2026-06-15", Status: domainrentbill.StatusCancelled, TotalAmount: 100},
		&domainrentbill.RentBill{ID: 14, ScheduledDate: "2026-06-15", Status: domainrentbill.StatusPaid, TotalAmount: 100, Settled: 200})
	s := newHomeTestService(
		[]*domainunit.Unit{{ID: 1, AccountID: testAccountID10}},
		nil,
		[]*domainrentbill.Book{b},
		nil,
		&fakeHomeRbacService{},
	)
	ctx := appcore.SetAccountIDToContext(t.Context(), testAccountID10)
	summary, err := s.GetHomeSummary(ctx)
	if err != nil || len(summary.Tasks.Rows) != 10 || summary.Tasks.Total <= 10 ||
		summary.Tasks.OutstandingLeases != 1 || summary.Tasks.Outstanding != 240000 ||
		summary.Tasks.OutstandingCount != 12 || summary.Tasks.Credit != 100 {
		t.Fatal(summary, err)
	}
	tasks, err := s.GetTasks(ctx, &TasksQuery{Kind: "collect", Offset: 10, Limit: 10})
	if err != nil || tasks.Total != 12 || len(tasks.Rows) != 2 || tasks.Rows[0].FollowUp != "" ||
		tasks.Rows[0].Description != "待收款" {
		t.Fatal(tasks, err)
	}
	grouped, err := s.GetTasks(ctx, &TasksQuery{Kind: "collect", GroupByLease: true, Limit: 1})
	if err != nil || grouped.LeaseCount != 1 || len(grouped.Rows) != 12 ||
		grouped.Rows[0].Date != "2024-02-15" || grouped.OutstandingCount != 12 {
		t.Fatalf("按户分页截断了同户欠款 %+v %v", grouped, err)
	}
}
