package billing

import (
	"context"
	"strings"
	"time"

	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/xerr"
)

var (
	errPending = xerr.New(209008, "仍有待收、待退或待补项目，请填写原因和跟进日期")
	errClosing = xerr.New(209009, "请先完成交接读数、费用核对，或选择先交房稍后结算")
	errLastDay = xerr.New(209010, "请确认最后计租日，不得晚于退房日或合同到期日")
)

type CheckoutCommand struct {
	Lease
	Version         int                   `json:"version"          validate:"min=1"`
	RequestID       string                `json:"request_id"`
	PreviewHash     string                `json:"preview_hash"`
	Date            string                `json:"checkout_date"    validate:"required"`
	LastRentDate    string                `json:"last_rent_date"`
	Readings        []ReadingInput        `json:"readings"         validate:"omitempty,dive"`
	TransferCredit  bool                  `json:"transfer_credit"`
	Offsets         []rentbill.Allocation `json:"offsets"`
	Deduction       int                   `json:"deduction"        validate:"min=0"`
	DeductionReason string                `json:"deduction_reason" validate:"max=255"`
	DepositRefund   int                   `json:"deposit_refund"   validate:"min=0"`
	RentRefund      int                   `json:"rent_refund"      validate:"min=0"`
	Received        int                   `json:"received"         validate:"min=0"`
	Channel         string                `json:"channel"`
	Reason          string                `json:"checkout_remark"  validate:"max=500"`
	FollowUp        string                `json:"follow_up_date"`
	Deferred        bool                  `json:"deferred"`
}

type SettlementBill struct {
	ID          int                  `json:"bill_id"`
	Date        string               `json:"scheduled_date"`
	Amount      int                  `json:"amount"`
	Settled     int                  `json:"settled"`
	Outstanding int                  `json:"outstanding"`
	Credit      int                  `json:"credit"`
	Offset      int                  `json:"offset"`
	Items       []*rentbill.BillItem `json:"items"`
}
type CheckoutPreview struct {
	Closing        []*meterreading.Line `json:"closing,omitempty"`
	PrepaidThrough string               `json:"prepaid_through,omitempty"`
	BilledThrough  string               `json:"billed_through,omitempty"`
	Days           int                  `json:"rent_days"`
	Hash           string               `json:"preview_hash"`
	Date           string               `json:"checkout_date"`
	LastRentDate   string               `json:"last_rent_date"`
	Missing        int                  `json:"missing_count"`
	MissingItems   []string             `json:"missing_items"`
	Bills          []SettlementBill     `json:"bills"`
	Changes        []rentbill.Change    `json:"changes"`
	DepositBefore  int                  `json:"deposit_before"`
	DepositBalance int                  `json:"deposit_balance"`
	Credit         int                  `json:"credit"`
	Outstanding    int                  `json:"outstanding"`
	Transferred    int                  `json:"transferred"`
	Pending        bool                 `json:"pending"`
}

func (s *Service) checkoutAccess(
	ctx context.Context,
	req *CheckoutCommand,
) (access, *rentbill.Book, error) {
	a, err := s.access(ctx, req.UnitID, rbac.PermissionTenantView, rbac.PermissionTenantManage)
	if err != nil {
		return a, nil, err
	}
	if !a.owner() && !req.Deferred {
		return a, nil, rbac.ErrForbidden
	}
	if !a.owner() && len(req.Readings) > 0 {
		for _, code := range []string{rbac.PermissionMeterReadingManage, rbac.PermissionMeterReadingView} {
			if err = s.permissions.RequireUnitPermission(ctx, a.actor, a.UnitID, code); err != nil {
				return a, nil, err
			}
		}
	}
	b, err := s.book(ctx, a, req.TenantID)
	if err == nil {
		a.TenantID = req.TenantID
		a.RoomID = b.Lease.RoomID
	}
	return a, b, err
}

func (s *Service) PreviewCheckout(
	ctx context.Context,
	req *CheckoutCommand,
) (*CheckoutPreview, error) {
	a, b, err := s.checkoutAccess(ctx, req)
	if err != nil {
		return nil, err
	}
	return s.prepareCheckout(b, a, req)
}

func (s *Service) Checkout(ctx context.Context, req *CheckoutCommand) (rentbill.Result, error) {
	a, _, err := s.checkoutAccess(ctx, req)
	if err != nil {
		return rentbill.Result{}, err
	}
	return s.change(ctx, a, "checkout", req.RequestID, req, func(b *rentbill.Book) error {
		quote, err := s.prepareCheckout(b, a, req)
		if err != nil {
			return err
		}
		if req.PreviewHash == "" || req.PreviewHash != quote.Hash {
			return rentbill.ErrBillChanged
		}
		if quote.Pending {
			if _, err := time.Parse(
				time.DateOnly,
				req.FollowUp,
			); err != nil || req.FollowUp < s.today() ||
				strings.TrimSpace(req.Reason) == "" {
				return errPending
			}
		}
		if quote.Missing > 0 && !req.Deferred {
			return errClosing
		}
		offset := 0
		for _, part := range req.Offsets {
			offset += part.Amount
		}
		b.Settlements = append(b.Settlements, rentbill.Settlement{
			RoomNo:          b.Lease.RoomNo,
			Received:        req.Received,
			RentRefund:      req.RentRefund,
			DepositRefund:   req.DepositRefund,
			Transferred:     quote.Transferred,
			DepositBefore:   quote.DepositBefore,
			Deducted:        req.Deduction,
			Offset:          offset,
			DeductionReason: req.DeductionReason,
			MissingItems:    quote.MissingItems,
			Date:            quote.Date,
			LastRentDate:    quote.LastRentDate,
			Version:         len(b.Settlements) + 1,
			ActorID:         a.actor,
			At:              s.now(),
			Reason:          req.Reason,
			FollowUp:        req.FollowUp,
			Deferred:        req.Deferred,
			Missing:         quote.Missing,
			Outstanding:     quote.Outstanding,
			Credit:          quote.Credit,
			DepositBalance:  quote.DepositBalance,
		})
		return nil
	})
}

// Use the same locked calculation for both previews and the final transaction.
func (s *Service) prepareCheckout(
	b *rentbill.Book,
	a access,
	req *CheckoutCommand,
) (*CheckoutPreview, error) {
	v := b.Lease
	now := s.now()
	if req.Version != v.Version {
		return nil, tenant.ErrConflict
	}
	revision := b.Revision()
	last := req.LastRentDate
	if last == "" {
		last = min(tenant.DayBefore(req.Date), v.EndDate)
	}
	if _, err := time.Parse(
		time.DateOnly,
		last,
	); err != nil || last > req.Date || last > v.EndDate ||
		last < tenant.DayBefore(v.StartDate) {
		return nil, errLastDay
	}
	if v.CheckoutDate == nil {
		if err := v.Checkout(req.Date, 0, req.Reason, s.today()); err != nil {
			return nil, err
		}
		v.LastRentDate = last
	} else if *v.CheckoutDate != req.Date || v.LastRentDate != last || req.Deferred {
		return nil, tenant.ErrArchived
	}
	if needsReview(b) && !req.Deferred {
		return nil, rentbill.ErrReviewRequired
	}
	for _, p := range b.Points {
		if p.Date > req.Date || p.At.In(shanghai).Format(time.DateOnly) > req.Date {
			return nil, meterreading.ErrPointDate
		}
	}
	if len(req.Readings) > 0 {
		points, err := makePoints(b, a.actor, req.Date, meterreading.Closing, req.Readings, now)
		if err != nil {
			return nil, err
		}
		b.AddPoints(points)
	}
	plan, err := b.Plan()
	if err != nil {
		return nil, err
	}
	copyReq := *req
	copyReq.PreviewHash, copyReq.RequestID = "", ""
	q := &CheckoutPreview{
		Hash:         rentbill.Digest([]any{revision, copyReq}),
		Date:         req.Date,
		LastRentDate: last,
		Bills:        []SettlementBill{},
		MissingItems: []string{},
	}
	for _, g := range plan.Groups {
		q.Missing += g.Missing
		for _, item := range g.MissingItems {
			q.MissingItems = append(q.MissingItems, g.Date+" · "+item)
		}
	}
	if req.Deferred &&
		(req.Deduction != 0 || req.DepositRefund != 0 || req.RentRefund != 0 || req.Received != 0 || req.TransferCredit || len(req.Offsets) > 0) {
		return nil, errClosing
	}
	startDay, _ := time.Parse(time.DateOnly, v.StartDate)
	lastDay, _ := time.Parse(time.DateOnly, last)
	q.Days = int(lastDay.Unix()/86400-startDay.Unix()/86400) + 1
	if !a.owner() {
		q.Pending = true
		q.MissingItems = nil
		return q, nil
	}
	for _, slot := range plan.Slots {
		if slot.Kind == meterreading.Closing {
			q.Closing = slot.Lines
		}
	}
	paid := make(map[string]string)
	for _, bill := range b.Bills {
		if bill.Status == rentbill.StatusCancelled {
			continue
		}
		for _, item := range bill.Items {
			line := item.Basis()
			if line.Kind != "RENT" || item.Amount == 0 {
				continue
			}
			q.BilledThrough = max(q.BilledThrough, line.End)
			if item.Settled >= item.Amount {
				paid[line.Start] = line.End
			}
		}
	}
	for cursor := v.StartDate; paid[cursor] != "" && paid[cursor] >= cursor; {
		q.PrepaidThrough = paid[cursor]
		cursor = tenant.DayAfter(q.PrepaidThrough)
	}
	q.Changes = plan.Changes
	if !req.Deferred {
		if err := b.ApplyChanges(plan.Changes, a.actor, "退租重算", now); err != nil {
			return nil, err
		}
		for _, group := range plan.Groups {
			if len(group.Lines) > 0 {
				if _, err := b.Issue(group, "退租结算", now); err != nil {
					return nil, err
				}
			}
		}
	}
	q.DepositBefore = b.DepositBalance()
	if req.TransferCredit {
		for _, from := range b.Bills {
			for _, to := range b.Bills {
				amount := min(from.Credit(), to.Balance())
				if amount <= 0 {
					continue
				}
				if err := b.Transfer(from.ID, to.ID, amount, a.actor, now); err != nil {
					return nil, err
				}
				q.Transferred += amount
			}
		}
	}
	offsets := map[int]int{}
	for _, target := range req.Offsets {
		if target.BillID == 0 || target.ItemID != 0 || offsets[target.BillID] != 0 {
			return nil, rentbill.ErrPaymentAmount
		}
		if err := b.Offset(target.BillID, target.Amount, a.actor, now); err != nil {
			return nil, err
		}
		offsets[target.BillID] += target.Amount
	}
	if req.Deduction != 0 {
		if err := b.UseDeposit(
			rentbill.Deduction,
			req.Deduction,
			req.DeductionReason,
			"",
			a.actor,
			now,
		); err != nil {
			return nil, err
		}
	}
	if req.DepositRefund != 0 {
		if err := b.UseDeposit(
			rentbill.DepositReturn,
			req.DepositRefund,
			"退租退押",
			req.Channel,
			a.actor,
			now,
		); err != nil {
			return nil, err
		}
	}
	if req.RentRefund != 0 {
		left := req.RentRefund
		for _, bill := range b.Bills {
			amount := min(left, bill.Credit())
			if amount <= 0 {
				continue
			}
			if err := b.RefundCredit(bill.ID, amount, "退租退回多收房租", a.actor, now); err != nil {
				return nil, err
			}
			left -= amount
		}
		if left != 0 {
			return nil, rentbill.ErrRefundAmount
		}
	}
	if req.Received != 0 {
		left := req.Received
		p := &rentbill.Payment{
			ActorID:    a.actor,
			Amount:     left,
			Channel:    req.Channel,
			OccurredAt: now,
			Reason:     "退租补交",
		}
		for _, bill := range b.Bills {
			n := min(left, bill.Balance())
			if n > 0 {
				p.Allocations = append(
					p.Allocations,
					rentbill.Allocation{BillID: bill.ID, Amount: n},
				)
				left -= n
			}
		}
		if err := b.Receive(p, now); err != nil {
			return nil, err
		}
	}
	v.Refund = new(b.DepositReturned())
	q.DepositBalance = b.DepositBalance()
	for _, bill := range b.Bills {
		if bill.Status == rentbill.StatusCancelled {
			continue
		}
		q.Outstanding += bill.Balance()
		q.Credit += bill.Credit()
		q.Bills = append(
			q.Bills,
			SettlementBill{
				ID:          bill.ID,
				Date:        bill.ScheduledDate,
				Amount:      bill.TotalAmount,
				Settled:     bill.Settled,
				Outstanding: bill.Balance(),
				Credit:      bill.Credit(),
				Offset:      offsets[bill.ID],
				Items:       bill.Items,
			},
		)
	}
	q.Pending = req.Deferred || q.Outstanding > 0 || q.Credit > 0 || q.DepositBalance > 0 ||
		q.Missing > 0
	return q, nil
}
