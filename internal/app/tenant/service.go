package tenant

import (
	"context"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	appcore "github.com/superwhys/rent-manager/internal/app"
	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	domainrbac "github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domaintenant "github.com/superwhys/rent-manager/internal/domain/tenant"
	domainunit "github.com/superwhys/rent-manager/internal/domain/unit"
)

type Service struct {
	books rentbill.BookRepository
	repo  domaintenant.Repository
	rooms domainroom.Repository
	units domainunit.Repository
	rbac  domainrbac.IRbacService
}

func NewService(
	repo domaintenant.Repository,
	rooms domainroom.Repository,
	units domainunit.Repository,
	rbac domainrbac.Repository,
	books rentbill.BookRepository,
) *Service {
	return &Service{
		books: books,
		repo:  repo,
		rooms: rooms,
		units: units,
		rbac:  domainrbac.NewRbacService(rbac),
	}
}

func (s *Service) owner(ctx context.Context, unitID int, write bool) (string, error) {
	id, err := appcore.AccountIDFromContext(ctx)
	if err != nil {
		return "", err
	}
	if err := s.rbac.RequireUnitPermission(
		ctx,
		id,
		unitID,
		domainrbac.PermissionTenantView,
	); err != nil {
		return "", err
	}
	if write {
		if err := s.rbac.RequireUnitPermission(
			ctx,
			id,
			unitID,
			domainrbac.PermissionTenantManage,
		); err != nil {
			return "", err
		}
	}
	unit, err := s.units.GetByID(ctx, unitID)
	if err != nil {
		return "", err
	}
	return unit.AccountID, nil
}

func (s *Service) List(ctx context.Context, query *UnitQuery) ([]*domaintenant.Tenant, error) {
	owner, err := s.owner(ctx, query.UnitID, false)
	if err != nil {
		return nil, err
	}
	return s.repo.List(ctx, owner, query.UnitID)
}

func (s *Service) Get(ctx context.Context, query *TenantQuery) (*domaintenant.Tenant, error) {
	owner, err := s.owner(ctx, query.UnitID, false)
	if err != nil {
		return nil, err
	}
	return s.repo.Get(ctx, owner, query.UnitID, query.TenantID)
}

type leaseDraft struct {
	lease   *domaintenant.Tenant
	preview *Preview
	options domaintenant.SaveOptions
}

func (s *Service) Preview(ctx context.Context, cmd *PreviewCommand) (*Preview, error) {
	owner, err := s.owner(ctx, cmd.UnitID, true)
	if err != nil {
		return nil, err
	}
	actor, err := appcore.AccountIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	draft, err := s.prepare(ctx, owner, actor, cmd)
	if err != nil {
		return nil, err
	}
	return draft.preview, nil
}

func (s *Service) prepare(
	ctx context.Context,
	owner, actor string,
	cmd *PreviewCommand,
) (*leaseDraft, error) {
	var book *rentbill.Book
	roomID := cmd.RoomID
	draft := &leaseDraft{}
	if cmd.ExistingID > 0 {
		scope := rentbill.Scope{Owner: owner, UnitID: cmd.UnitID, TenantID: cmd.ExistingID}
		books, err := s.books.List(ctx, scope)
		if err != nil {
			return nil, err
		}
		if len(books) != 1 {
			return nil, domaintenant.ErrNotFound
		}
		book = books[0]
		if book.Lease.CheckoutDate != nil {
			return nil, domaintenant.ErrArchived
		}
		if book.Lease.Version != cmd.Version || roomID != 0 && roomID != book.Lease.RoomID {
			return nil, domaintenant.ErrConflict
		}
		if len(book.Reviews) > 0 {
			return nil, rentbill.ErrReviewRequired
		}
		draft.options.Revision = book.Revision()
		roomID = book.Lease.RoomID
	}
	room, err := s.rooms.Get(ctx, owner, roomID)
	if err != nil {
		return nil, err
	}
	if room.UnitID != cmd.UnitID {
		return nil, domainroom.ErrNotFound
	}
	today := domaintenant.Today()
	expected := room.Price
	if book != nil {
		expected = book.Lease.TermAt(book.Lease.EndDate).MonthlyRent
	}
	rent := expected
	if cmd.MonthlyRent != nil {
		rent = *cmd.MonthlyRent
	}
	if rent != expected || cmd.RefreshItems || cmd.AdjustTerms {
		if err := s.rbac.RequireUnitPermission(
			ctx,
			actor,
			cmd.UnitID,
			domainrbac.PermissionRoomManage,
		); err != nil {
			return nil, err
		}
	}
	if book == nil {
		if cmd.AdjustTerms || cmd.RefreshItems || cmd.ExistingID < 0 {
			return nil, domaintenant.ErrLockedTerms
		}
		if cmd.PaymentMonths < 1 {
			return nil, domaintenant.ErrPaymentMonths
		}
		amount, err := domaintenant.DepositAmount(rent, cmd.DepositMonths, cmd.DepositAmount)
		if err != nil {
			return nil, err
		}
		draft.lease = &domaintenant.Tenant{
			RoomID:        room.ID,
			UnitID:        room.UnitID,
			RoomNo:        room.RoomNo,
			Name:          cmd.Name,
			Phone:         cmd.Phone,
			StartDate:     cmd.StartDate,
			EndDate:       cmd.EndDate,
			MonthlyRent:   rent,
			Deposit:       amount,
			DepositMonths: cmd.DepositMonths,
			Remark:        cmd.Remark,
			Terms: []domaintenant.Term{
				{
					EffectiveFrom: cmd.StartDate,
					MonthlyRent:   rent,
					PaymentMonths: cmd.PaymentMonths,
					Reason:        "入住",
				},
			},
		}
	} else {
		draft.lease = book.Lease
		if err := changeLease(book, cmd, rent, today); err != nil {
			return nil, err
		}
	}
	v := draft.lease
	v.ListingPrice = room.Price
	term := &v.Terms[len(v.Terms)-1]
	term.ActorID = actor
	draft.options.CheckFees = book == nil || cmd.RefreshItems
	if draft.options.CheckFees {
		term.Items = domaintenant.SnapshotFees(room.MeterItems)
	}
	if cmd.AdjustTerms {
		prev := v.Terms[len(v.Terms)-2]
		if term.MonthlyRent == expected && term.PaymentMonths == prev.PaymentMonths &&
			slices.Equal(term.Items, prev.Items) {
			return nil, domaintenant.ErrNoChanges
		}
	}
	if len(cmd.Openings) > 0 {
		if err := s.openings(ctx, actor, v, cmd.Openings); err != nil {
			return nil, err
		}
	}
	if err := v.Validate(today); err != nil {
		return nil, err
	}
	preview, err := previewCalendar(v, today)
	if err != nil {
		return nil, err
	}
	if book != nil {
		plan, err := book.Plan()
		if err != nil {
			return nil, err
		}
		preview.ReviewRequired = len(plan.Changes) > 0
		if actor == owner {
			preview.Changes = plan.Changes
		}
	}
	if book == nil {
		prior, err := s.repo.Previous(ctx, owner, v)
		if err != nil {
			return nil, err
		}
		draft.options.Revision = rentbill.Digest(prior)
		for _, input := range v.Openings {
			point := meterreading.Point{
				Date:   v.StartDate,
				ItemID: input.MeterItemID,
				Value:  *input.Reading,
			}
			if err := meterreading.ConnectOpening(&point, prior); err != nil {
				return nil, err
			}
		}
		if len(prior) > 0 &&
			(actor == owner || s.rbac.RequireUnitPermission(ctx, actor, v.UnitID, domainrbac.PermissionMeterReadingView) == nil) {
			preview.Handover = prior
		}
	}
	preview.Hash = rentbill.Digest([]any{actor, v, draft.options.Revision})
	draft.preview = preview
	return draft, nil
}

func changeLease(book *rentbill.Book, cmd *PreviewCommand, rent int, today string) error {
	v := book.Lease
	if cmd.DepositMonths != nil || cmd.DepositAmount != nil ||
		cmd.StartDate != "" && cmd.StartDate != v.StartDate {
		return domaintenant.ErrLockedTerms
	}
	if !cmd.AdjustTerms {
		return v.Extend(cmd.EndDate, rent, cmd.EffectiveFrom, cmd.PaymentMonths, today)
	}
	if cmd.EndDate != "" && cmd.EndDate != v.EndDate {
		return domaintenant.ErrLockedTerms
	}
	last := -1
	for _, bill := range book.Bills {
		if bill.Status == rentbill.StatusCancelled {
			continue
		}
		for _, item := range bill.Items {
			if item.Original.Kind == "RENT" {
				last = max(last, item.Original.MonthIndex)
			}
		}
	}
	return v.AdjustTerms(cmd.EffectiveFrom, rent, cmd.PaymentMonths, last, cmd.Reason)
}

func (s *Service) openings(
	ctx context.Context,
	actor string,
	v *domaintenant.Tenant,
	readings []domaintenant.Opening,
) error {
	if v.ID != 0 {
		return domaintenant.ErrLockedTerms
	}
	if err := s.rbac.RequireUnitPermission(
		ctx,
		actor,
		v.UnitID,
		domainrbac.PermissionMeterReadingManage,
	); err != nil {
		return err
	}
	seen := map[int]bool{}
	for _, reading := range readings {
		if reading.Reading == nil || *reading.Reading < 0 || math.IsNaN(*reading.Reading) ||
			math.IsInf(*reading.Reading, 0) {
			return meterreading.ErrInvalidCurrentReading
		}
		if seen[reading.MeterItemID] {
			return meterreading.ErrDuplicateMeterItem
		}
		for _, m := range v.Terms[0].Items {
			if m.ID == reading.MeterItemID && m.CalcType == meteritem.CalcTypeDifference {
				seen[m.ID] = true
			}
		}
		if !seen[reading.MeterItemID] {
			return meterreading.ErrRoomMeterItemNotAssigned
		}
	}
	v.Openings = readings
	return nil
}

func previewCalendar(v *domaintenant.Tenant, today string) (*Preview, error) {
	months, err := v.Calendar()
	if err != nil {
		return nil, err
	}
	preview := &Preview{
		Term:          v.Terms[len(v.Terms)-1],
		DepositAmount: v.Deposit,
		FirstTotal:    v.Deposit,
		Months:        months,
	}
	for _, m := range months {
		for _, c := range m.Charges {
			if c.DueDate == v.StartDate {
				if c.Amount > meteritem.MaxFixedAmount-preview.FirstTotal {
					return nil, domaintenant.ErrAmount
				}
				preview.FirstTotal += c.Amount
			}
		}
	}
	if n := len(v.Terms); n > 1 && preview.Term.PaymentMonths != v.Terms[n-2].PaymentMonths {
		if i := preview.Term.PaymentFrom; i < len(months) {
			preview.PaymentChangeDate = months[i].Start
		}
	}
	from := max(today, domaintenant.DayAfter(v.StartDate))
	preview.NextRentDate, preview.NextReadingDate = v.NextDates(from)
	return preview, nil
}

func (s *Service) Create(ctx context.Context, cmd *CreateCommand) (*domaintenant.Tenant, error) {
	return s.confirm(ctx, "check-in", &PreviewCommand{CreateCommand: *cmd})
}

func (s *Service) Renew(ctx context.Context, cmd *RenewCommand) (*domaintenant.Tenant, error) {
	return s.confirm(ctx, "renew", cmd.preview(false))
}

func (s *Service) AdjustTerms(
	ctx context.Context,
	cmd *RenewCommand,
) (*domaintenant.Tenant, error) {
	return s.confirm(ctx, "terms", cmd.preview(true))
}

func (cmd *RenewCommand) preview(adjust bool) *PreviewCommand {
	return &PreviewCommand{
		CreateCommand: CreateCommand{
			UnitQuery:   cmd.UnitQuery,
			PreviewHash: cmd.PreviewHash,
			RequestID:   cmd.RequestID,
			Details: Details{
				EndDate:       cmd.EndDate,
				MonthlyRent:   cmd.MonthlyRent,
				PaymentMonths: cmd.PaymentMonths,
			},
		},
		ExistingID: cmd.TenantID, Version: cmd.Version, EffectiveFrom: cmd.EffectiveFrom,
		RefreshItems: cmd.RefreshItems, AdjustTerms: adjust, Reason: cmd.Reason,
	}
}

func (s *Service) confirm(
	ctx context.Context,
	action string,
	cmd *PreviewCommand,
) (*domaintenant.Tenant, error) {
	owner, err := s.owner(ctx, cmd.UnitID, true)
	if err != nil {
		return nil, err
	}
	actor, err := appcore.AccountIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	op := domaintenant.SaveOptions{
		Action:    action,
		ActorID:   actor,
		RequestID: cmd.RequestID,
		Digest:    rentbill.Digest([]any{cmd.UnitID, cmd}),
	}
	if strings.TrimSpace(op.RequestID) == "" || utf8.RuneCountInString(op.RequestID) > 64 ||
		op.Digest == "" {
		return nil, rentbill.ErrOperation
	}
	id, err := s.repo.Completed(ctx, op)
	if err != nil {
		return nil, err
	}
	if id > 0 {
		return s.repo.Get(ctx, owner, cmd.UnitID, id)
	}
	draft, err := s.prepare(ctx, owner, actor, cmd)
	if err != nil {
		return nil, err
	}
	if cmd.PreviewHash == "" || cmd.PreviewHash != draft.preview.Hash {
		return nil, domaintenant.ErrConflict
	}
	if action == "check-in" {
		if cmd.CollectOnCheckIn && actor != owner {
			if draft.lease.Deposit > 0 {
				return nil, domainrbac.ErrForbidden
			}
			if err := domainrbac.RequireBillCollection(ctx, s.rbac, actor, cmd.UnitID); err != nil {
				return nil, err
			}
		}
		op.FirstTotal = draft.preview.FirstTotal
		op.CollectOnCheckIn = cmd.CollectOnCheckIn
		op.PaymentRemark = strings.TrimSpace(cmd.PaymentRemark)
	}
	op.Revision, op.CheckFees = draft.options.Revision, draft.options.CheckFees
	return s.repo.Save(ctx, owner, draft.lease, op)
}

func (s *Service) Update(ctx context.Context, cmd *UpdateCommand) (*domaintenant.Tenant, error) {
	v, owner, err := s.current(ctx, cmd.ChangeCommand)
	if err != nil {
		return nil, err
	}
	if cmd.StartDate != "" && cmd.StartDate != v.StartDate ||
		cmd.EndDate != "" && cmd.EndDate != v.EndDate ||
		cmd.MonthlyRent != nil && *cmd.MonthlyRent != v.TermAt(domaintenant.Today()).MonthlyRent ||
		cmd.DepositAmount != nil && *cmd.DepositAmount != v.Deposit ||
		cmd.DepositMonths != nil ||
		cmd.PaymentMonths != 0 {
		return nil, domaintenant.ErrLockedTerms
	}
	v.Name, v.Phone, v.Remark = cmd.Name, cmd.Phone, cmd.Remark
	if err := v.Validate(domaintenant.Today()); err != nil {
		return nil, err
	}
	return s.repo.Save(ctx, owner, v, domaintenant.SaveOptions{})
}

func (s *Service) current(
	ctx context.Context,
	cmd ChangeCommand,
) (*domaintenant.Tenant, string, error) {
	owner, err := s.owner(ctx, cmd.UnitID, true)
	if err != nil {
		return nil, "", err
	}
	v, err := s.repo.Get(ctx, owner, cmd.UnitID, cmd.TenantID)
	if err != nil {
		return nil, "", err
	}
	if v.CheckoutDate != nil {
		return nil, "", domaintenant.ErrArchived
	}
	if v.Version != cmd.Version {
		return nil, "", domaintenant.ErrConflict
	}
	return v, owner, nil
}
