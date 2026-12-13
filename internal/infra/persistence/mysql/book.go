package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

type BookRepository struct{ q *query.Query }

func NewBookRepository(db *gorm.DB) *BookRepository { return &BookRepository{q: query.Use(db)} }

func (r *BookRepository) PaymentRoom(ctx context.Context, id int) (int, int, error) {
	p := r.q.Payment
	row, err := p.WithContext(ctx).Select(p.RoomID, p.TenantID).Where(p.ID.Eq(id)).Take()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, 0, rentbill.ErrPaymentSource
	}
	if err != nil {
		return 0, 0, err
	}
	return row.RoomID, row.TenantID, nil
}

func decodeBillItems(rows []*models.BillItem) ([]*rentbill.BillItem, error) {
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	items := make([]*rentbill.BillItem, 0, len(rows))
	for _, row := range rows {
		item := &rentbill.BillItem{
			ID:      row.ID,
			Amount:  row.Amount,
			Settled: row.Settled,
			Waived:  row.Waived,
		}
		if err := json.Unmarshal([]byte(row.SnapshotJSON), &item.Original); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(row.AdjustmentsJSON), &item.Adjustments); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func toPayment(row *models.Payment) *rentbill.Payment {
	p := &rentbill.Payment{
		ID:         row.ID,
		ActorID:    row.ActorID,
		Kind:       row.Kind,
		Amount:     row.Amount,
		Channel:    row.Channel,
		OccurredAt: row.OccurredAt,
		CreatedAt:  row.CreatedAt,
		OriginalID: row.OriginalID,
		Reason:     row.Reason,
	}
	sort.Slice(
		row.Allocations,
		func(i, j int) bool { return row.Allocations[i].ID < row.Allocations[j].ID },
	)
	for _, a := range row.Allocations {
		p.Allocations = append(
			p.Allocations,
			rentbill.Allocation{BillID: a.BillID, ItemID: a.ItemID, Amount: a.Amount},
		)
	}
	return p
}

func toPoint(m *models.MeterReading) meterreading.Point {
	p := meterreading.Point{
		ID:            m.ID,
		ItemID:        m.MeterItemID,
		Date:          m.ScheduledDate,
		Kind:          m.Kind,
		At:            m.ReadingTime,
		Value:         m.CurrentReading,
		Version:       m.Version,
		NewBaseline:   m.NewBaseline,
		Combined:      m.Combined,
		SharedPointID: m.SharedPointID,
	}
	if m.ReaderID != nil {
		p.ReaderID = *m.ReaderID
	}
	if m.Remark != nil {
		p.Remark = *m.Remark
	}
	if p.Kind == meterreading.Opening {
		p.Vacancy = m.UsageAmount
	}
	return p
}

// Scope the entire read to the owner's room set before loading children. One
// query per collection avoids per-lease lookups on the daily work list.
func (r *BookRepository) List(ctx context.Context, scope rentbill.Scope) ([]*rentbill.Book, error) {
	if scope.UnitID <= 0 || scope.Owner == "" {
		return nil, tenant.ErrNotFound
	}
	q := r.q
	t := q.Tenant
	tenants := (&TenantRepository{q: q}).scoped(ctx, scope.Owner, scope.UnitID)
	if scope.TenantID > 0 {
		tenants = tenants.Where(t.ID.Eq(scope.TenantID))
	}
	if scope.RoomID > 0 {
		tenants = tenants.Where(t.RoomID.Eq(scope.RoomID))
	}
	rows, err := tenants.Order(t.ID.Asc()).Find()
	if err != nil {
		return nil, err
	}
	if scope.WithHandover && scope.TenantID > 0 && len(rows) == 1 && rows[0].CheckoutDate != nil {
		prior := rows[0]
		after, err := (&TenantRepository{q: q}).scoped(ctx, scope.Owner, scope.UnitID).
			Where(t.RoomID.Eq(prior.RoomID), t.ID.Gt(prior.ID), t.StartDate.Eq(*prior.CheckoutDate)).
			Order(t.ID.Asc()).Take()
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if after != nil {
			rows = append(rows, after)
		}
	}
	books := make([]*rentbill.Book, 0, len(rows))
	byID := make(map[int]*rentbill.Book, len(rows))
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		lease, err := toDomainTenant(row)
		if err != nil {
			return nil, err
		}
		b := &rentbill.Book{Lease: lease}
		books = append(books, b)
		byID[row.ID] = b
		ids = append(ids, row.ID)
	}
	if len(ids) == 0 {
		return books, nil
	}
	m := q.MeterReading
	readings, err := m.WithContext(ctx).
		Where(m.TenantID.In(ids...), m.DeletedAt.IsNull()).
		Order(m.ID.Asc()).
		Find()
	if err != nil {
		return nil, err
	}
	for _, row := range readings {
		b := byID[row.TenantID]
		if row.RoomID != b.Lease.RoomID {
			return nil, tenant.ErrNotFound
		}
		b.Points = append(b.Points, toPoint(row))
	}
	bill := q.RentBill
	bills, err := bill.WithContext(ctx).
		Where(bill.TenantID.In(ids...), bill.DeletedAt.IsNull()).
		Order(bill.ID.Asc()).
		Preload(bill.Items).
		Find()
	if err != nil {
		return nil, err
	}
	for _, row := range bills {
		b := byID[row.TenantID]
		if row.RoomID != b.Lease.RoomID {
			return nil, tenant.ErrNotFound
		}
		v, err := toDomainRentBill(row)
		if err != nil {
			return nil, err
		}
		b.Bills = append(b.Bills, v)
	}
	p := q.Payment
	payments, err := p.WithContext(ctx).
		Where(p.TenantID.In(ids...)).
		Order(p.ID.Asc()).
		Preload(p.Allocations).
		Find()
	if err != nil {
		return nil, err
	}
	for _, row := range payments {
		b := byID[row.TenantID]
		if row.RoomID != b.Lease.RoomID {
			return nil, tenant.ErrNotFound
		}
		b.Payments = append(b.Payments, toPayment(row))
	}
	s := q.CheckoutSettlement
	settlements, err := s.WithContext(ctx).Where(s.TenantID.In(ids...)).Order(s.ID.Asc()).Find()
	if err != nil {
		return nil, err
	}
	for _, row := range settlements {
		var value rentbill.Settlement
		if err := json.Unmarshal([]byte(row.SnapshotJSON), &value); err != nil {
			return nil, err
		}
		b := byID[row.TenantID]
		b.Settlements = append(b.Settlements, value)
	}
	rev := q.MeterReview
	reviews, err := rev.WithContext(ctx).
		Where(rev.TenantID.In(ids...), rev.ResolvedAt.IsNull()).
		Order(rev.ID.Asc()).
		Find()
	if err != nil {
		return nil, err
	}
	for _, row := range reviews {
		review := &rentbill.MeterReview{ID: row.ID, ActorID: row.ActorID}
		if err := json.Unmarshal([]byte(row.PointsJSON), &review.Points); err != nil {
			return nil, err
		}
		b := byID[row.TenantID]
		b.Reviews = append(b.Reviews, review)
	}
	if scope.WithHandover && scope.TenantID > 0 && len(books) == 2 {
		books[0].Following = books[1]
		books = books[:1]
	}
	return books, nil
}

func (r *BookRepository) Change(
	ctx context.Context,
	op rentbill.Mutation,
	apply func(*rentbill.Book) error,
) (rentbill.Result, error) {
	var result rentbill.Result
	if err := op.Validate(); err != nil {
		return result, err
	}
	err := NewRepositoryFactory(
		r.q.UnderlyingDB(),
	).WithTransaction(ctx, func(repos Repositories) error {
		store := repos.Books
		q := store.q
		// Every write for the room (including check-in and reassignment) takes this
		// lock first. Acquire it before a repeatable-read snapshot can be opened.
		room := q.Room
		_, err := accountRooms(
			ctx,
			q,
			op.Owner,
		).Where(room.ID.Eq(op.RoomID), room.UnitID.Eq(op.UnitID)).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Take()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tenant.ErrNotFound
		}
		if err != nil {
			return err
		}
		o := q.BillingOperation
		previous, err := o.WithContext(ctx).
			Where(o.ActorID.Eq(op.ActorID), o.Action.Eq(op.Action), o.RequestID.Eq(op.RequestID)).
			Take()
		if err == nil {
			if previous.Digest != op.Digest || previous.TenantID != op.TenantID {
				return rentbill.ErrOperation
			}
			return json.Unmarshal([]byte(previous.ResultJSON), &result)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		books, err := store.List(ctx, op.Scope)
		if err != nil {
			return err
		}
		if len(books) != 1 {
			return tenant.ErrNotFound
		}
		b := books[0]
		versions := map[int]int{}
		for _, v := range b.Bills {
			versions[v.ID] = v.Version
		}
		nFollowing := 0
		if next := b.Following; next != nil {
			nFollowing = len(next.Points)
			for _, bill := range next.Bills {
				versions[bill.ID] = bill.Version
			}
		}
		settlements := len(b.Settlements)
		if err := apply(b); err != nil {
			return err
		}
		result = rentbill.Result{
			TenantID:   b.Lease.ID,
			PointIDs:   []int{},
			PaymentIDs: []int{},
			BillIDs:    []int{},
		}
		if err := store.persist(ctx, b, op, versions, &result); err != nil {
			return err
		}
		if next := b.Following; next != nil && len(next.Points) > nFollowing {
			if op.ActorID != op.Owner || op.Action != "read" || next.Lease.RoomID != op.RoomID {
				return meterreading.ErrSharedPoint
			}
			paired := op
			paired.TenantID = next.Lease.ID
			if err := store.persist(ctx, next, paired, versions, &result); err != nil {
				return err
			}
		}
		if len(b.Settlements) > settlements {
			if err := store.saveSettlement(ctx, b, &result); err != nil {
				return err
			}
		} else if b.Lease.CheckoutDate != nil && b.Lease.Refund != nil && *b.Lease.Refund != b.DepositReturned() {
			t := q.Tenant
			if _, err := t.WithContext(ctx).Where(t.ID.Eq(op.TenantID), t.RoomID.Eq(op.RoomID)).
				UpdateSimple(t.Refund.Value(b.DepositReturned()), t.Version.Value(b.Lease.Version+1)); err != nil {
				return err
			}
		}
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return o.WithContext(ctx).
			Create(&models.BillingOperation{ActorID: op.ActorID, Action: op.Action, RequestID: op.RequestID, Digest: op.Digest, TenantID: op.TenantID, ResultJSON: string(data)})
	})
	if isConstraintError(err) {
		return rentbill.Result{}, rentbill.ErrBillChanged
	}
	if err != nil {
		return rentbill.Result{}, err
	}
	return result, nil
}
