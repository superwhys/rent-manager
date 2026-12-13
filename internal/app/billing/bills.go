package billing

import (
	"context"
	"fmt"
	"sort"
	"strings"

	apiBill "github.com/superwhys/rent-manager/internal/app/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/xerr"
)

func (s *Service) RoomBills(
	ctx context.Context,
	req *RoomBillQuery,
) ([]apiBill.RentBillResponse, error) {
	a, err := s.roomAccess(ctx, req.RoomID, rbac.PermissionRentBillView)
	if err != nil {
		return nil, err
	}
	page, err := s.page(ctx, a, req.BillFilters)
	if err != nil {
		return nil, err
	}
	return page.Bills, nil
}

func (s *Service) UnitBills(
	ctx context.Context,
	req *BillQuery,
) ([]apiBill.RentBillResponse, error) {
	page, err := s.Bills(ctx, req)
	if err != nil {
		return nil, err
	}
	return page.Bills, nil
}

func (s *Service) Bills(ctx context.Context, req *BillQuery) (*BillPage, error) {
	a, err := s.access(ctx, req.UnitID, rbac.PermissionRentBillView)
	if err != nil {
		return nil, err
	}
	a.RoomID = req.RoomID
	return s.page(ctx, a, req.BillFilters)
}

func (s *Service) page(ctx context.Context, a access, req BillFilters) (*BillPage, error) {
	from, to, err := dateRange(req.Month, req.From, req.To)
	if err != nil {
		return nil, err
	}
	list, err := s.bills.List(
		ctx,
		a.Owner,
		rentbill.ListQuery{
			UnitID:      a.UnitID,
			RoomID:      a.RoomID,
			TenantID:    req.TenantID,
			FromDate:    from,
			ToDate:      to,
			FeeKind:     req.FeeKind,
			SummaryOnly: true,
		},
	)
	if err != nil {
		return nil, err
	}
	canRoom, err := s.allowed(ctx, a, rbac.PermissionRoomView)
	if err != nil {
		return nil, err
	}
	page := &BillPage{Bills: []apiBill.RentBillResponse{}}
	today := s.today()
	for _, bill := range list {
		switch req.Status {
		case "":
		case "PARTIAL":
			if bill.Balance() == 0 || bill.Settled == 0 {
				continue
			}
		case "OVERDUE":
			if bill.DaysOverdue(today) == 0 {
				continue
			}
		case "CREDIT":
			if bill.Credit() == 0 {
				continue
			}
		case rentbill.StatusPaid:
			if bill.Status != rentbill.StatusPaid || bill.Credit() != 0 {
				continue
			}
		default:
			if req.Status != bill.Status {
				continue
			}
		}
		if bill.Status != rentbill.StatusCancelled {
			page.Amount += bill.TotalAmount
			page.Settled += min(bill.Settled, bill.TotalAmount)
			page.Outstanding += bill.Balance()
			page.Credit += bill.Credit()
		}
		page.Total++
		if page.Total <= req.Offset || req.Limit > 0 && len(page.Bills) >= req.Limit {
			continue
		}
		row := apiBill.ToRentBillResponse(bill)
		if !canRoom {
			row.RoomNo = ""
		}
		page.Bills = append(page.Bills, row)
	}
	return page, nil
}

func issueHash(b *rentbill.Book, g *rentbill.Group) string {
	// Issuing a different date in the same batch does not invalidate this group.
	scope := rentbill.Book{Lease: b.Lease, Points: b.Points, Reviews: b.Reviews}
	for _, bill := range b.Bills {
		if bill.ScheduledDate == g.Date {
			scope.Bills = append(scope.Bills, bill)
		}
	}
	return rentbill.Digest([]any{scope.Revision(), g})
}

func (s *Service) Preview(ctx context.Context, req *BillQuery) ([]Due, error) {
	a, err := s.access(ctx, req.UnitID, rbac.PermissionRentBillView, rbac.PermissionRentBillManage)
	if err != nil {
		return nil, err
	}
	from, to, err := dateRange(req.Month, req.From, req.To)
	if err != nil {
		return nil, err
	}
	if to == "" || to > s.today() {
		to = s.today()
	}
	canRoom, err := s.allowed(ctx, a, rbac.PermissionRoomView)
	if err != nil {
		return nil, err
	}
	seeReadings, err := s.allowed(ctx, a, rbac.PermissionMeterReadingView)
	if err != nil {
		return nil, err
	}
	showTerms, err := s.allowed(ctx, a, rbac.PermissionTenantView)
	if err != nil {
		return nil, err
	}
	a.RoomID, a.TenantID = req.RoomID, req.TenantID
	books, err := s.books.List(ctx, a.Scope)
	if err != nil {
		return nil, err
	}
	rows := []Due{}
	for _, b := range books {
		plan, err := b.Plan()
		if err != nil {
			return nil, err
		}
		for _, g := range plan.Groups {
			if !includes(g.Date, from, to) {
				continue
			}
			g = g.SelectFee(req.FeeKind)
			if g == nil {
				continue
			}
			row := Due{
				FeeKind:       req.FeeKind,
				Group:         *g,
				TenantID:      b.Lease.ID,
				RoomID:        b.Lease.RoomID,
				PaymentMonths: b.Lease.PaymentMonthsAt(g.Date),
				PreviewHash:   issueHash(b, g),
				Review:        len(plan.Changes) > 0 || needsReview(b),
			}
			for _, previous := range b.Bills {
				if previous.ScheduledDate <= g.Date {
					row.PreviousBalance += previous.Balance()
				}
			}
			if showTerms {
				row.DepositMonths = b.Lease.DepositMonths
			}
			if canRoom {
				row.RoomNo = b.Lease.RoomNo
				row.Floor = &b.Lease.Floor
			}
			if !seeReadings {
				row.MissingItems = nil
				for i := range row.Lines {
					row.Lines[i].Reading = nil
				}
			}
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date < rows[j].Date
		}
		if rows[i].Floor != nil && rows[j].Floor != nil && *rows[i].Floor != *rows[j].Floor {
			return *rows[i].Floor < *rows[j].Floor
		}
		return rows[i].RoomNo < rows[j].RoomNo
	})
	return rows, nil
}

func (s *Service) Generate(ctx context.Context, req *GenerateCommand) ([]IssueResult, error) {
	a, err := s.access(ctx, req.UnitID, rbac.PermissionRentBillView, rbac.PermissionRentBillManage)
	if err != nil {
		return nil, err
	}
	if len(req.Selections) == 0 || req.RequestID == "" {
		return nil, rentbill.ErrOperation
	}
	out := make([]IssueResult, 0, len(req.Selections))
	for _, choice := range req.Selections {
		a.TenantID, a.RoomID = choice.TenantID, choice.RoomID
		body := []any{req.UnitID, choice, req.Remark}
		key := fmt.Sprintf("%s/%d/%s", req.RequestID, choice.TenantID, choice.Date)
		result, err := s.change(ctx, a, "issue", key, body, func(b *rentbill.Book) error {
			p, err := b.Plan()
			if err != nil {
				return err
			}
			if len(p.Changes) > 0 || needsReview(b) {
				return rentbill.ErrReviewRequired
			}
			group := p.Group(choice.Date).SelectFee(choice.FeeKind)
			if group == nil {
				return rentbill.ErrAlreadyCovered
			}
			if choice.Date > s.today() {
				return rentbill.ErrInvalidDueDate
			}
			if choice.PreviewHash != issueHash(b, group) {
				return rentbill.ErrBillChanged
			}
			if group.Missing > 0 && (!choice.AllowMissing || len(group.Lines) == 0) {
				return rentbill.ErrMeterReadingMissing
			}
			bill, err := b.Issue(group, req.Remark, s.now())
			if err != nil {
				return err
			}
			for _, previous := range b.Bills {
				if previous.Status == rentbill.StatusCancelled &&
					previous.ScheduledDate == choice.Date && group.Covers(previous) {
					bill.ReplacesID = previous.ID
				}
			}
			return nil
		})
		row := IssueResult{Result: result, RoomID: choice.RoomID, Date: choice.Date}
		if err != nil {
			if len(req.Selections) == 1 {
				return nil, err
			}
			row.TenantID = choice.TenantID
			row.Error = "开单失败，请刷新后重试"
			if e, ok := xerr.AsErrcode(err); ok {
				row.Error = e.Error()
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *Service) MutateBill(
	ctx context.Context,
	action string,
	req *BillAction,
) (rentbill.Result, error) {
	var empty rentbill.Result
	bill, err := s.bills.GetByID(ctx, req.ID)
	if err != nil {
		return empty, err
	}
	a, err := s.roomAccess(ctx, bill.RoomID, rbac.PermissionRentBillView)
	if err != nil {
		return empty, err
	}
	if !a.owner() {
		if action == "adjustments" || req.Waive {
			return empty, rbac.ErrForbidden
		}
		if err = s.permissions.RequireUnitPermission(
			ctx,
			a.actor,
			a.UnitID,
			rbac.PermissionRentBillManage,
		); err != nil {
			return empty, err
		}
	}
	a.TenantID = bill.TenantID
	return s.change(
		ctx,
		a,
		action,
		req.RequestID,
		[]any{req.ID, req},
		func(b *rentbill.Book) error {
			v := b.Bill(req.ID)
			if v == nil || v.Version != req.Version {
				return rentbill.ErrBillChanged
			}
			if needsReview(b) {
				return rentbill.ErrReviewRequired
			}
			if action != "adjustments" || req.PreviewHash == "" {
				plan, err := b.Plan()
				if err != nil {
					return err
				}
				if len(plan.Changes) > 0 {
					return rentbill.ErrReviewRequired
				}
			}
			reason := strings.TrimSpace(req.Reason)
			now := s.now()
			if action == "reissue" {
				if v.Status != rentbill.StatusCancelled {
					return rentbill.ErrBillChanged
				}
				p, err := b.Plan()
				if err != nil {
					return err
				}
				g := p.Group(v.ScheduledDate)
				if g == nil || !g.Covers(v) {
					return rentbill.ErrAlreadyCovered
				}
				if req.PreviewHash != issueHash(b, g) || len(p.Changes) > 0 {
					return rentbill.ErrBillChanged
				}
				if g.Missing > 0 {
					return rentbill.ErrMeterReadingMissing
				}
				created, err := b.Issue(g, reason, now)
				if err != nil {
					return err
				}
				created.ReplacesID = v.ID
				return nil
			}
			if v.Status == rentbill.StatusCancelled {
				return rentbill.ErrCancelled
			}
			switch action {
			case "regenerate":
				if b.HasTransactions(v) {
					return rentbill.ErrSettled
				}
				group, err := b.Replacement(v)
				if err != nil {
					return err
				}
				if group == nil || req.PreviewHash != issueHash(b, group) {
					return rentbill.ErrBillChanged
				}
				v.Status = rentbill.StatusCancelled
				if err := v.Refresh(now); err != nil {
					return err
				}
				created, err := b.Issue(group, reason, now)
				if err != nil {
					return err
				}
				created.ReplacesID = v.ID
				return nil
			case "cancel":
				if reason == "" {
					return rentbill.ErrPaymentReason
				}
				if b.HasTransactions(v) {
					return rentbill.ErrSettled
				}
				if req.Waive {
					for _, row := range v.Items {
						row.Adjustments = append(
							row.Adjustments,
							rentbill.Adjustment{
								At:      now,
								ActorID: a.actor,
								Delta:   -row.Amount,
								Reason:  reason,
							},
						)
						row.Amount = 0
						row.Waived = true
					}
				} else {
					v.Status = rentbill.StatusCancelled
				}
				v.Remark = &reason
			case "adjustments":
				if req.PreviewHash != "" {
					if req.PreviewHash != b.Revision() || reason == "" {
						return rentbill.ErrBillChanged
					}
					plan, err := b.Plan()
					if err != nil {
						return err
					}
					if len(plan.Changes) == 0 {
						return rentbill.ErrAlreadyCovered
					}
					return b.ApplyChanges(plan.Changes, a.actor, reason, now)
				}
				if req.Waive {
					item := v.Item(req.ItemID)
					if item == nil {
						return rentbill.ErrInvalidAdjustment
					}
					req.Delta = -item.Amount
					if err := b.Adjust(v.ID, item.ID, req.Delta, reason, a.actor, now); err != nil {
						return err
					}
					item.Waived = true
					return nil
				}
				return b.Adjust(v.ID, req.ItemID, req.Delta, reason, a.actor, now)
			case "notify-record":
				if v.NotifiedDate != "" || v.Balance() == 0 {
					return rentbill.ErrBillChanged
				}
				day := req.NotifiedDate
				if day == "" {
					day = s.today()
				}
				deadline := req.DueDate
				if deadline == "" {
					deadline = max(day, v.ScheduledDate)
				}
				if _, _, err := dateRange(
					"",
					day,
					deadline,
				); err != nil || day > s.today() ||
					deadline < v.ScheduledDate {
					return rentbill.ErrInvalidDueDate
				}
				v.NotifiedDate, v.DueDate = day, deadline
			case "follow-up":
				if _, _, err := dateRange("", req.FollowUpDate, ""); err != nil || reason == "" {
					return rentbill.ErrInvalidDueDate
				}
				v.FollowUpDate, v.FollowUp = req.FollowUpDate, reason
				v.FollowUps = append(
					v.FollowUps,
					rentbill.FollowUp{
						ActorID: a.actor,
						At:      now,
						Date:    req.FollowUpDate,
						Note:    reason,
					},
				)
			default:
				return xerr.ErrBadRequest
			}
			return v.Refresh(now)
		},
	)
}

// Detail returns frozen lines without a separate meter permission. The latest
// review state is checked again when the browser requests an image export.
func (s *Service) Detail(
	ctx context.Context,
	req *apiBill.RentBillIDQuery,
) (apiBill.RentBillDetailResponse, error) {
	var out apiBill.RentBillDetailResponse
	bill, err := s.bills.GetByID(ctx, req.RentBillID)
	if err != nil {
		return out, err
	}
	a, err := s.roomAccess(ctx, bill.RoomID, rbac.PermissionRentBillView)
	if err != nil {
		return out, err
	}
	b, err := s.book(ctx, a, bill.TenantID)
	if err != nil {
		return out, err
	}
	bill = b.Bill(req.RentBillID)
	if bill == nil {
		return out, rentbill.ErrNotFound
	}
	out = apiBill.ToRentBillDetailResponse(bill)
	out.UnitID = a.UnitID
	canRoom, err := s.allowed(ctx, a, rbac.PermissionRoomView)
	if err != nil {
		return out, err
	}
	if !canRoom {
		out.RoomNo = ""
	}
	plan, err := b.Plan()
	if err != nil {
		return out, err
	}
	showDeposit, err := s.allowed(ctx, a, rbac.PermissionTenantView)
	if err != nil {
		return out, err
	}
	if showDeposit {
		out.DepositMonths = b.Lease.DepositMonths
	}
	for _, other := range b.Bills {
		if other.ID != bill.ID && other.ScheduledDate <= bill.ScheduledDate {
			out.OtherBalance += other.Balance()
		}
	}
	for _, p := range b.Payments {
		allocated := 0
		for _, part := range p.Allocations {
			if part.BillID == bill.ID {
				allocated += part.Amount
			}
		}
		if allocated == 0 {
			continue
		}
		out.History = append(
			out.History,
			apiBill.BillEntry{
				ID:         p.ID,
				Kind:       p.Kind,
				Channel:    p.Channel,
				Amount:     allocated,
				OccurredAt: p.OccurredAt,
			},
		)
		switch p.Kind {
		case rentbill.Receipt, rentbill.Refund, rentbill.Reversal:
			out.Cash += allocated
		default:
			out.Internal += allocated
		}
	}
	out.ReviewRequired = needsReview(b) || len(plan.Changes) > 0
	if !out.ReviewRequired && bill.Status != rentbill.StatusCancelled && !b.HasTransactions(bill) {
		manage, err := s.allowed(ctx, a, rbac.PermissionRentBillManage)
		if err != nil {
			return out, err
		}
		if manage {
			group, err := b.Replacement(bill)
			if err != nil {
				return out, err
			}
			if group != nil {
				out.Regeneration = &apiBill.RegenerationPreview{Amount: group.Amount, PreviewHash: issueHash(b, group)}
			}
		}
	}
	return out, nil
}
