package home

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/superwhys/rent-manager/internal/app"
	"github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/room"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/domain/unit"
)

var homeLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

type Service struct {
	unitRepo    unit.Repository
	roomRepo    room.Repository
	books       rentbill.BookRepository
	rbacService rbac.IRbacService
	now         func() time.Time
}

func NewService(
	units unit.Repository,
	rooms room.Repository,
	books rentbill.BookRepository,
	permissions rbac.Repository,
) *Service {
	return &Service{
		unitRepo:    units,
		roomRepo:    rooms,
		books:       books,
		rbacService: rbac.NewRbacService(permissions),
		now:         time.Now,
	}
}

type visibility struct{ rooms, bills, readings, tenants bool }

func (s *Service) visibility(ctx context.Context, id string, u *unit.Unit) (visibility, error) {
	v := visibility{}
	for code, allowed := range map[string]*bool{
		rbac.PermissionRoomView: &v.rooms, rbac.PermissionRentBillView: &v.bills,
		rbac.PermissionMeterReadingView: &v.readings, rbac.PermissionTenantView: &v.tenants,
	} {
		if id == u.AccountID {
			*allowed = true
			continue
		}
		err := s.rbacService.RequireUnitPermission(ctx, id, u.ID, code)
		if errors.Is(err, rbac.ErrForbidden) || errors.Is(err, rbac.ErrUnitNotInAccount) {
			continue
		}
		if err != nil {
			return v, err
		}
		*allowed = true
	}
	return v, nil
}

func (s *Service) GetHomeSummary(ctx context.Context) (*Summary, error) {
	result, err := s.overview(ctx, 0, s.now().In(homeLocation), false, "")
	if err != nil {
		return nil, err
	}
	result.Tasks.Rows = result.Tasks.Rows[:min(10, result.Tasks.Total)]
	return result, nil
}

func (s *Service) GetTasks(ctx context.Context, q *TasksQuery) (*TaskPage, error) {
	for _, date := range []string{q.From, q.To} {
		if date != "" {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				return nil, rentbill.ErrInvalidDueDate
			}
		}
	}
	if q.To != "" && q.From > q.To {
		return nil, rentbill.ErrInvalidDueDate
	}
	now := s.now().In(homeLocation)
	summary, err := s.overview(ctx, q.UnitID, now, false, q.To)
	if err != nil {
		return nil, err
	}
	tasks := summary.Tasks
	rows := []Task{}
	for _, t := range tasks.Rows {
		if q.From != "" && t.Date < q.From || q.To != "" && t.Date > q.To {
			continue
		}
		if q.FeeKind != "" && !slices.Contains(t.Fees, q.FeeKind) {
			continue
		}
		switch q.Kind {
		case "":
		case "unissued":
			if t.Date > now.Format(time.DateOnly) ||
				(t.Kind != "read" && t.Kind != "issue" && t.Kind != "review") {
				continue
			}
		case "upcoming":
			if t.Date <= now.Format(time.DateOnly) ||
				t.Date > now.AddDate(0, 0, 7).Format(time.DateOnly) {
				continue
			}
		case "today":
			if t.Date != now.Format(time.DateOnly) && t.FollowUp != now.Format(time.DateOnly) {
				continue
			}
		case "overdue":
			if t.OverdueDays == 0 {
				continue
			}
		default:
			if t.Kind != q.Kind {
				continue
			}
		}
		rows = append(rows, t)
	}
	if q.Kind == "today" {
		sort.SliceStable(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if a.UnitID != b.UnitID {
				return a.UnitID < b.UnitID
			}
			if a.Floor != nil && b.Floor != nil && *a.Floor != *b.Floor {
				return *a.Floor < *b.Floor
			}
			return a.RoomNo < b.RoomNo
		})
	}
	tasks.Total = len(rows)
	indices := make(map[int]int)
	tasks.Rows = []Task{}
	for i, row := range rows {
		if _, seen := indices[row.TenantID]; !seen {
			indices[row.TenantID] = len(indices)
		}
		if q.GroupByLease {
			i = indices[row.TenantID]
		}
		if i >= q.Offset && (q.Limit == 0 || i-q.Offset < q.Limit) {
			tasks.Rows = append(tasks.Rows, row)
		}
	}
	tasks.LeaseCount = len(indices)
	return &tasks, nil
}

func (s *Service) overview(
	ctx context.Context,
	uid int,
	end time.Time,
	reportOnly bool,
	through string,
) (*Summary, error) {
	id, err := app.AccountIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	units, err := s.unitRepo.List(ctx, unit.ListQuery{AccountID: id, Scope: unit.ListScopeAll})
	if err != nil {
		return nil, err
	}
	now := s.now().In(homeLocation)
	today := now.Format(time.DateOnly)
	if through == "" {
		through = now.AddDate(0, 0, 7).Format(time.DateOnly)
	}
	result := &Summary{
		CurrentMonth: now.Format("2006-01"),
		Report:       newReport(end),
		LeaseAlerts:  []LeaseAlert{},
		Tasks:        TaskPage{Rows: []Task{}},
	}
	for _, u := range units {
		if uid != 0 && u.ID != uid {
			continue
		}
		result.BuildingCount++
		view, err := s.visibility(ctx, id, u)
		if err != nil {
			return nil, err
		}
		if view.readings {
			result.Tasks.ReadingUnits++
		}
		if !reportOnly && view.rooms {
			result.RoomUnitCount++
			for _, vacant := range []bool{true, false} {
				n, err := s.roomRepo.Count(
					ctx,
					u.AccountID,
					room.ListQuery{UnitID: u.ID, IsActive: &vacant},
				)
				if err != nil {
					return nil, err
				}
				if vacant {
					result.VacantRoomCount += n
				} else {
					result.RentedRoomCount += n
				}
				result.RoomCount += n
			}
		}
		if !view.bills && (reportOnly || !view.readings && !view.tenants) {
			continue
		}
		if view.bills {
			result.Report.UnitCount++
			if view.tenants {
				result.Report.DepositUnits++
			}
		}
		books, err := s.books.List(ctx, rentbill.Scope{Owner: u.AccountID, UnitID: u.ID})
		if err != nil {
			return nil, err
		}
		expiring := 0
		expiryLimit := now.AddDate(0, 0, 30).Format(time.DateOnly)
		for _, b := range books {
			if view.bills {
				result.Report.addBook(u, b, today, view, reportOnly)
			}
			if view.tenants && b.Lease.CheckoutDate == nil &&
				b.Lease.EndDate <= expiryLimit {
				expiring++
			}
			if err := result.addTasks(
				u,
				b,
				view,
				today,
				through,
				max(through, expiryLimit),
			); err != nil {
				return nil, err
			}
		}
		if expiring > 0 {
			result.LeaseAlerts = append(
				result.LeaseAlerts,
				LeaseAlert{UnitID: u.ID, UnitName: u.Name, Count: expiring},
			)
		}
	}
	if uid != 0 && result.BuildingCount == 0 {
		return nil, rbac.ErrForbidden
	}
	months := result.Report.Months
	current, previous := months[len(months)-1], months[len(months)-2]
	result.CurrentMonthIncomeCents = current.NetIncome
	result.PreviousMonthIncomeCents = previous.NetIncome
	result.CurrentMonthUnpaidBillCount = current.UnpaidCount
	result.MonthlyIncomeGrowthCents = current.NetIncome - previous.NetIncome
	result.finishTasks(today)
	return result, nil
}

func (s *Summary) addTasks(
	u *unit.Unit,
	b *rentbill.Book,
	view visibility,
	today, until, expiryLimit string,
) error {
	v := b.Lease
	base := Task{
		UnitID:   u.ID,
		UnitName: u.Name,
		TenantID: v.ID,
		RoomID:   v.RoomID,
		Archived: v.CheckoutDate != nil,
	}
	if view.rooms || view.readings || view.tenants {
		base.RoomNo = v.RoomNo
		base.Floor = &v.Floor
	}
	if view.tenants {
		base.Name, base.Phone = v.Name, v.Phone
	}
	plan, err := b.Plan()
	if err != nil {
		return err
	}
	tasks := &s.Tasks
	if v.CheckoutDate == nil && view.tenants && v.EndDate <= expiryLimit {
		row := base
		row.Kind, row.Description, row.Date = "expiry", "合同到期 · 确认续租或交房", v.EndDate
		if v.EndDate < today {
			row.Description = "待确认续住或交房"
			row.Date = tenant.DayAfter(v.EndDate)
		}
		tasks.Rows = append(tasks.Rows, row)
	}
	pending := len(b.Reviews) > 0 || len(plan.Changes) > 0
	if pending && view.bills {
		row := base
		row.Date, row.Kind, row.Description = today, "review", "抄表或租约变更，需核对金额"
		tasks.Rows = append(tasks.Rows, row)
	}
	unissued := map[string]bool{}
	for _, g := range plan.Groups {
		if g.Date > until {
			continue
		}
		row := base
		row.Date = g.Date
		if g.Missing > 0 && view.readings {
			row.Missing = g.Missing
			row.Fees = []string{"METER"}
			row.Kind = "read"
			row.Description = "待抄 " + strings.Join(g.MissingItems, "、")
			if g.Date == v.StartDate {
				row.Description = "补入住表底 · " + strings.Join(g.MissingItems, "、")
			}
			if g.Date <= today {
				tasks.Missing += g.Missing
			}
		}
		if view.bills && (len(g.Lines) > 0 || g.Missing > 0) {
			if g.Date <= today {
				period := g.Date[:7]
				if month := s.Report.month(period); month != nil {
					month.Expected += g.Amount
				}
				if month := s.Report.month(period); month != nil && !unissued[period] {
					month.Unissued++
					unissued[period] = true
				}
			}
			if row.Kind == "" {
				row.Kind = "issue"
				row.Description = "待出账"
				if g.Missing > 0 {
					row.Description = "缺读数，等待抄表"
				}
			}
			if len(g.Lines) > 0 {
				fees := map[string]bool{}
				for _, line := range g.Lines {
					fees[line.Kind] = true
				}
				var parts []string
				for _, fee := range []struct{ key, label string }{{"RENT", "房租"}, {"FIXED", "固定费"}, {"METER", "水电"}} {
					if fees[fee.key] {
						if !slices.Contains(row.Fees, fee.key) {
							row.Fees = append(row.Fees, fee.key)
						}
						parts = append(parts, fee.label)
					}
				}
				row.Description += " · " + strings.Join(parts, " + ")
				row.Amount = &g.Amount
			}
		}
		if row.Kind != "" {
			tasks.Rows = append(tasks.Rows, row)
		}
	}
	if len(unissued) > 0 || pending && view.bills {
		tasks.Unissued++
	}
	if !view.bills {
		return nil
	}
	if view.tenants {
		tasks.Deposits += b.DepositBalance()
	}
	owed, overdue, credit := 0, false, 0
	for _, bill := range b.Bills {
		if bill.Balance() == 0 && bill.Credit() == 0 {
			continue
		}
		row := base
		row.Date = bill.DueDate
		row.BillID = bill.ID
		row.Settled = bill.Settled
		for _, item := range bill.Items {
			if !slices.Contains(row.Fees, item.Original.Kind) {
				row.Fees = append(row.Fees, item.Original.Kind)
			}
		}
		row.FollowUp = bill.FollowUpDate
		if bill.Credit() > 0 {
			credit += bill.Credit()
			row.Kind, row.Description, row.Amount = "credit", "多收待退或转抵", new(bill.Credit())
		} else {
			owed += bill.Balance()
			row.Kind, row.Description, row.Amount = "collect", "等待收款", new(bill.Balance())
			row.OverdueDays = bill.DaysOverdue(today)
			if bill.NotifiedDate == "" {
				row.Description = "已出账 · 待通知"
			}
			if row.OverdueDays > 0 {
				row.Description = fmt.Sprintf("逾期 %d 天", row.OverdueDays)
				tasks.OverdueCount++
				tasks.Overdue += bill.Balance()
				tasks.Longest = max(tasks.Longest, row.OverdueDays)
				overdue = true
			}
		}
		tasks.Rows = append(tasks.Rows, row)
	}
	if overdue {
		tasks.OverdueLeases++
	}
	tasks.Credit += credit
	if !view.tenants {
		return nil
	}
	if v.CheckoutDate == nil {
		if b.DepositReceived() < v.Deposit {
			row := base
			row.Date, row.Kind, row.Description, row.Amount = v.StartDate, "deposit", "押金待收", new(
				v.Deposit-b.DepositReceived(),
			)
			tasks.Rows = append(tasks.Rows, row)
		}
		return nil
	}
	deferred := len(b.Settlements) > 0 && b.Settlements[len(b.Settlements)-1].Deferred
	if owed > 0 || credit > 0 || len(plan.Groups) > 0 || pending || b.DepositBalance() > 0 ||
		deferred {
		tasks.PendingCount++
		tasks.PendingRefund += b.DepositBalance() + credit
		row := base
		row.Kind, row.Description, row.Date = "checkout", "退租待结算", *v.CheckoutDate
		if len(b.Settlements) > 0 {
			row.FollowUp = b.Settlements[len(b.Settlements)-1].FollowUp
		}
		tasks.Rows = append(tasks.Rows, row)
	}
	return nil
}

func (s *Summary) finishTasks(today string) {
	tasks := &s.Tasks
	tasks.Total = len(tasks.Rows)
	todayIDs := map[int]bool{}
	leases := map[int]bool{}
	for _, r := range tasks.Rows {
		leases[r.TenantID] = true
		if r.Date == today || r.FollowUp == today {
			tasks.TodayMissing += r.Missing
			todayIDs[r.TenantID] = true
		}
	}
	tasks.LeaseCount = len(leases)
	tasks.TodayCount = len(todayIDs)
	rank := func(t Task) int {
		switch {
		case t.OverdueDays > 0:
			return 0
		case t.Date == today || t.FollowUp == today:
			return 1
		case t.Date < today:
			return 2
		default:
			return 3
		}
	}
	sort.SliceStable(tasks.Rows, func(i, j int) bool {
		a, b := tasks.Rows[i], tasks.Rows[j]
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		return a.RoomNo < b.RoomNo
	})
	for _, row := range tasks.Rows[:min(10, len(tasks.Rows))] {
		s.Todos = append(
			s.Todos,
			Todo{
				UnitID:      row.UnitID,
				PeriodMonth: row.Date[:7],
				Tag:         row.Kind,
				Title:       row.UnitName,
				Description: row.Description,
			},
		)
	}
}
