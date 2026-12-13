package billing

import (
	"context"
	"strings"

	apiBill "github.com/superwhys/rent-manager/internal/app/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
)

func (s *Service) canCollect(ctx context.Context, a access) error {
	ok, err := s.allowed(ctx, a, rbac.PermissionRentBillManage)
	if err != nil || ok {
		return err
	}
	return s.permissions.RequireUnitPermission(
		ctx,
		a.actor,
		a.UnitID,
		rbac.PermissionRentBillCollect,
	)
}

func (s *Service) Account(ctx context.Context, req *Lease) (*Account, error) {
	a, err := s.access(ctx, req.UnitID, rbac.PermissionRentBillView)
	if err != nil {
		return nil, err
	}
	b, err := s.book(ctx, a, req.TenantID)
	if err != nil {
		return nil, err
	}
	showRooms, err := s.allowed(ctx, a, rbac.PermissionRoomView)
	if err != nil {
		return nil, err
	}
	showDeposit, err := s.allowed(ctx, a, rbac.PermissionTenantView)
	if err != nil {
		return nil, err
	}
	result := &Account{
		TenantID: req.TenantID,
		RoomID:   b.Lease.RoomID,
		Revision: b.Revision(),
		Bills:    []apiBill.RentBillDetailResponse{},
		Payments: []*rentbill.Payment{},
	}
	if showDeposit {
		result.DepositBalance = new(b.DepositBalance())
		result.DepositAmount = &b.Lease.Deposit
		result.DepositReceived = new(b.DepositReceived())
		if a.owner() {
			result.Settlements = b.Settlements
		}
	}
	for _, bill := range b.Bills {
		row := apiBill.ToRentBillDetailResponse(bill)
		if !showRooms {
			row.RoomNo = ""
		}
		result.Bills = append(result.Bills, row)
		result.Outstanding += bill.Balance()
		result.Credit += bill.Credit()
	}
	for _, p := range b.Payments {
		if !showDeposit {
			// A combined initial receipt may include a deposit. Omit this portion
			// and any internal notes from the bill-only view.
			public := *p
			public.Allocations = nil
			public.Amount = 0
			public.Reason = ""
			for _, part := range p.Allocations {
				if part.BillID != 0 {
					public.Allocations = append(public.Allocations, part)
					public.Amount += part.Amount
				}
			}
			if len(public.Allocations) == 0 {
				continue
			}
			if p.Kind == rentbill.Transfer || p.Kind == rentbill.Restore {
				public.Amount = p.Amount
			}
			if public.Amount < 0 {
				public.Amount = -public.Amount
			}
			p = &public
		}
		result.Payments = append(result.Payments, p)
	}
	plan, err := b.Plan()
	if err != nil {
		return nil, err
	}
	result.ReviewRequired = needsReview(b) || len(plan.Changes) > 0
	if a.owner() {
		result.Changes = plan.Changes
		result.Reviews = b.Reviews
	}
	return result, nil
}

func (s *Service) Pay(ctx context.Context, req *PaymentCommand) (rentbill.Result, error) {
	var empty rentbill.Result
	a, err := s.access(ctx, req.UnitID, rbac.PermissionRentBillView)
	if err != nil {
		return empty, err
	}
	if err = s.canCollect(ctx, a); err != nil {
		return empty, err
	}
	a.TenantID = req.TenantID
	if req.Action == "" {
		req.Action = rentbill.Receipt
	}
	if !a.owner() {
		if req.Action != rentbill.Receipt {
			return empty, rbac.ErrForbidden
		}
		for _, part := range req.Allocations {
			if part.BillID == 0 {
				return empty, rbac.ErrForbidden
			}
		}
	}
	book, err := s.book(ctx, a, req.TenantID)
	if err != nil {
		return empty, err
	}
	a.RoomID = book.Lease.RoomID
	return s.change(ctx, a, "payment", req.RequestID, req, func(b *rentbill.Book) error {
		if req.Revision != b.Revision() {
			return rentbill.ErrBillChanged
		}
		if needsReview(b) {
			return rentbill.ErrReviewRequired
		}
		plan, err := b.Plan()
		if err != nil {
			return err
		}
		if len(plan.Changes) > 0 {
			return rentbill.ErrReviewRequired
		}
		now := s.now()
		switch req.Action {
		case rentbill.Receipt:
			at := now
			if req.OccurredAt != nil {
				at = *req.OccurredAt
			}
			for _, part := range req.Allocations {
				if part.BillID < 0 || part.ItemID < 0 || part.BillID != 0 && part.Version <= 0 {
					return rentbill.ErrBillChanged
				}
				if part.BillID == 0 && b.Lease.CheckoutDate != nil {
					return rentbill.ErrDepositBalance
				}
			}
			p := &rentbill.Payment{
				Amount:      req.Amount,
				Channel:     req.Channel,
				OccurredAt:  at,
				Reason:      strings.TrimSpace(req.Reason),
				ActorID:     a.actor,
				Allocations: req.Allocations,
			}
			return b.Receive(p, now)
		case rentbill.Offset:
			return b.Offset(req.TargetBillID, req.Amount, a.actor, now)
		case rentbill.Transfer:
			return b.Transfer(req.SourceBillID, req.TargetBillID, req.Amount, a.actor, now)
		case rentbill.DepositReturn, rentbill.Deduction:
			return b.UseDeposit(req.Action, req.Amount, req.Reason, req.Channel, a.actor, now)
		default:
			return rentbill.ErrPaymentSource
		}
	})
}

func (s *Service) Correct(
	ctx context.Context,
	action string,
	req *PaymentCorrection,
) (rentbill.Result, error) {
	var empty rentbill.Result
	roomID, tenantID, err := s.books.PaymentRoom(ctx, req.ID)
	if err != nil {
		return empty, err
	}
	a, err := s.roomAccess(ctx, roomID, rbac.PermissionRentBillView)
	if err != nil {
		return empty, err
	}
	if !a.owner() {
		return empty, rbac.ErrForbidden
	}
	a.TenantID = tenantID
	return s.change(
		ctx,
		a,
		action,
		req.RequestID,
		[]any{req.ID, req},
		func(b *rentbill.Book) error {
			if b.Revision() != req.Revision {
				return rentbill.ErrBillChanged
			}
			if action == "reverse" {
				return b.Reverse(req.ID, req.Reason, a.actor, s.now())
			}
			return b.Refund(req.ID, req.Amount, req.Reason, a.actor, s.now())
		},
	)
}
