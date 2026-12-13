package home

import (
	"context"
	"sort"
	"time"

	domainrbac "github.com/superwhys/rent-manager/internal/domain/rbac"
	domainrentbill "github.com/superwhys/rent-manager/internal/domain/rentbill"
	domainunit "github.com/superwhys/rent-manager/internal/domain/unit"
)

func newReport(end time.Time) Report {
	first := time.Date(end.Year(), end.Month(), 1, 0, 0, 0, 0, end.Location())
	months := make([]Month, 12)
	for i := range months {
		months[i].PeriodMonth = first.AddDate(0, i-11, 0).Format("2006-01")
	}
	return Report{Months: months}
}

func (r *Report) month(period string) *Month {
	for i := range r.Months {
		if r.Months[i].PeriodMonth == period {
			return &r.Months[i]
		}
	}
	return nil
}

func (r *Report) addBook(
	u *domainunit.Unit,
	b *domainrentbill.Book,
	today string,
	view visibility,
	detail bool,
) {
	for _, v := range b.Bills {
		m := r.month(v.PeriodMonth)
		if m == nil || v.Status == domainrentbill.StatusCancelled {
			continue
		}
		m.Received += min(v.Settled, v.TotalAmount)
		m.Unpaid += v.Balance()
		if v.Balance() > 0 {
			m.UnpaidCount++
		} else {
			m.PaidCount++
		}
		if v.DaysOverdue(today) > 0 {
			m.Overdue += v.Balance()
		}
		m.Credit += v.Credit()
		m.BaseRent += v.BaseRent
		m.MeterFee += v.MeterFee
		m.FixedFee += v.FixedFee
	}
	corrected := map[int]bool{}
	for _, p := range b.Payments {
		if p.Kind == domainrentbill.Reversal {
			corrected[p.OriginalID] = true
		}
	}
	for _, p := range b.Payments {
		if corrected[p.ID] || p.Kind == domainrentbill.Reversal {
			continue
		}
		at := p.OccurredAt.In(homeLocation)
		m := r.month(at.Format("2006-01"))
		if m == nil {
			continue
		}
		cash, deposit := p.Cash()
		if !view.tenants {
			deposit = 0
		}
		if cash == 0 && deposit == 0 {
			continue
		}
		m.Income += max(0, cash)
		m.Refunded += max(0, -cash)
		m.NetIncome += cash
		m.DepositIn += max(0, deposit)
		m.DepositOut += max(0, -deposit)
		if detail {
			row := CashEntry{
				ID:       p.ID,
				UnitID:   u.ID,
				UnitName: u.Name,
				RoomID:   b.Lease.RoomID,
				TenantID: b.Lease.ID,
				Date:     at.Format(time.RFC3339),
				Channel:  p.Channel,
				Income:   cash,
				Deposit:  deposit,
				ActorID:  p.ActorID,
			}
			if view.rooms {
				row.RoomNo = b.Lease.RoomNo
			}
			r.Cash = append(r.Cash, row)
		}
	}
}

func (s *Service) GetReport(ctx context.Context, q *ReportQuery) (*Report, error) {
	end := s.now().In(homeLocation)
	if q.PeriodMonth != "" {
		date, err := time.ParseInLocation("2006-01", q.PeriodMonth, homeLocation)
		if err != nil || date.Year() < 1 {
			return nil, domainrentbill.ErrInvalidPeriodMonth
		}
		end = date
	}
	summary, err := s.overview(ctx, q.UnitID, end, true, "")
	if err != nil {
		return nil, err
	}
	if q.UnitID != 0 && summary.Report.UnitCount == 0 {
		return nil, domainrbac.ErrForbidden
	}
	sort.SliceStable(
		summary.Report.Cash,
		func(i, j int) bool { return summary.Report.Cash[i].Date > summary.Report.Cash[j].Date },
	)
	return &summary.Report, nil
}
