package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"

	"gorm.io/gen"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domaintenant "github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

type TenantRepository struct{ q *query.Query }

func NewTenantRepository(
	db *gorm.DB,
) *TenantRepository {
	return &TenantRepository{q: query.Use(db)}
}

func (r *TenantRepository) scoped(
	ctx context.Context,
	accountID string,
	unitID int,
) query.ITenantDo {
	room, t := r.q.Room, r.q.Tenant
	rooms := accountRooms(ctx, r.q, accountID).Where(room.UnitID.Eq(unitID)).Select(room.ID)
	return t.WithContext(ctx).Where(gen.Columns{t.RoomID}.In(rooms)).Preload(t.Room, t.Terms)
}

func (r *TenantRepository) Get(
	ctx context.Context,
	accountID string,
	unitID, id int,
) (*domaintenant.Tenant, error) {
	record, err := r.scoped(ctx, accountID, unitID).Where(r.q.Tenant.ID.Eq(id)).Take()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domaintenant.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return toDomainTenant(record)
}

func (r *TenantRepository) List(
	ctx context.Context,
	accountID string,
	unitID int,
) ([]*domaintenant.Tenant, error) {
	t := r.q.Tenant
	records, err := r.scoped(ctx, accountID, unitID).
		Order(t.CheckoutDate.Asc(), t.EndDate.Asc(), t.ID.Desc()).
		Find()
	if err != nil {
		return nil, err
	}
	list := make([]*domaintenant.Tenant, 0, len(records))
	for _, record := range records {
		v, err := toDomainTenant(record)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, nil
}

func (r *TenantRepository) Completed(
	ctx context.Context,
	op domaintenant.SaveOptions,
) (int, error) {
	o := r.q.BillingOperation
	row, err := o.WithContext(ctx).
		Where(o.ActorID.Eq(op.ActorID), o.Action.Eq(op.Action), o.RequestID.Eq(op.RequestID)).
		Take()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if row.Digest != op.Digest {
		return 0, rentbill.ErrOperation
	}
	return row.TenantID, nil
}

// Save 与记账和交房共用房间锁，防止确认时覆盖另一人的操作。
func (r *TenantRepository) Save(
	ctx context.Context,
	accountID string,
	v *domaintenant.Tenant,
	op domaintenant.SaveOptions,
) (*domaintenant.Tenant, error) {
	id := v.ID
	err := query.Use(r.q.UnderlyingDB().WithContext(ctx)).Transaction(func(tx *query.Query) error {
		room, t := tx.Room, tx.Tenant
		current, err := accountRooms(
			ctx,
			tx,
			accountID,
		).Where(room.ID.Eq(v.RoomID), room.UnitID.Eq(v.UnitID)).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Take()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domainroom.ErrNotFound
		}
		if err != nil {
			return err
		}
		if op.Action != "" {
			previous, err := (&TenantRepository{q: tx}).Completed(ctx, op)
			if err != nil {
				return err
			}
			if previous > 0 {
				id = previous
				return nil
			}
		}
		var prior []domaintenant.Handover
		if id == 0 {
			prior, err = (&TenantRepository{q: tx}).Previous(ctx, accountID, v)
			if err != nil {
				return err
			}
			if op.Revision != rentbill.Digest(prior) {
				return domaintenant.ErrConflict
			}
		} else if op.Revision != "" {
			scope := rentbill.Scope{
				Owner:    accountID,
				UnitID:   v.UnitID,
				RoomID:   v.RoomID,
				TenantID: v.ID,
			}
			books, err := (&BookRepository{q: tx}).List(ctx, scope)
			if err != nil {
				return err
			}
			if len(books) != 1 || books[0].Revision() != op.Revision {
				return domaintenant.ErrConflict
			}
		}
		if op.CheckFees {
			latest, err := room.WithContext(ctx).
				Where(room.ID.Eq(v.RoomID)).
				Preload(room.MeterItems).
				Take()
			if err != nil {
				return err
			}
			fees := domaintenant.SnapshotFees(toDomainRoom(latest).MeterItems)
			if len(v.Terms) == 0 || !slices.Equal(v.Terms[len(v.Terms)-1].Items, fees) {
				return domaintenant.ErrConflict
			}
		}
		if v.CheckoutDate != nil || current.RoomNo != v.RoomNo ||
			id == 0 && current.Price != v.ListingPrice {
			return domaintenant.ErrConflict
		}

		if id == 0 {
			count, err := t.WithContext(ctx).
				Where(t.RoomID.Eq(v.RoomID), t.CheckoutDate.IsNull()).
				Count()
			if err != nil {
				return err
			}
			if count > 0 {
				return domaintenant.ErrOccupied
			}
		}
		overlap, err := t.WithContext(ctx).
			Where(t.RoomID.Eq(v.RoomID), t.ID.Neq(id)).
			Where(t.WithContext(ctx).Where(t.CheckoutDate.Gt(v.StartDate)).Or(t.LastRentDate.Gte(v.StartDate))).
			Count()
		if err != nil {
			return err
		}
		if overlap > 0 {
			return domaintenant.ErrOverlap
		}
		renewals, err := json.Marshal(append([]domaintenant.Renewal{}, v.Renewals...))
		if err != nil {
			return err
		}
		if id == 0 {
			record := &models.Tenant{
				RoomID:      v.RoomID,
				Name:        v.Name,
				Phone:       v.Phone,
				StartDate:   v.StartDate,
				EndDate:     v.EndDate,
				MonthlyRent: v.MonthlyRent,
				Deposit:     v.Deposit, DepositMonths: v.DepositMonths,
				Remark:       v.Remark,
				RenewalsJSON: string(renewals),
			}
			if err := t.WithContext(ctx).Create(record); err != nil {
				return err
			}
			id = record.ID
		} else {
			result, err := t.WithContext(ctx).
				Where(t.ID.Eq(id), t.RoomID.Eq(v.RoomID), t.Version.Eq(v.Version), t.CheckoutDate.IsNull()).
				UpdateSimple(t.Version.Value(v.Version+1), t.Name.Value(v.Name), t.Phone.Value(v.Phone),
					t.EndDate.Value(v.EndDate),
					t.Remark.Value(v.Remark), t.RenewalsJSON.Value(string(renewals)))
			if err != nil {
				return err
			}
			if result.RowsAffected != 1 {
				return domaintenant.ErrConflict
			}
		}
		if len(v.Terms) > 0 {
			term := v.Terms[len(v.Terms)-1]
			m := tx.TenantTerm
			n, err := m.WithContext(ctx).Where(m.TenantID.Eq(id)).Count()
			if err != nil {
				return err
			}
			if int(n) < len(v.Terms) {
				if int(n)+1 != len(v.Terms) {
					return domaintenant.ErrConflict
				}
				data, err := json.Marshal(term.Items)
				if err != nil {
					return err
				}
				if err := m.WithContext(ctx).Create(&models.TenantTerm{
					TenantID:      id,
					EffectiveFrom: term.EffectiveFrom,
					MonthlyRent:   term.MonthlyRent,
					PaymentMonths: term.PaymentMonths,
					PaymentFrom:   term.PaymentFrom,
					ItemsJSON:     string(data),
					ActorID:       term.ActorID,
					Reason:        term.Reason,
				}); err != nil {
					return err
				}
			}
			if v.ID == 0 {
				if err := saveOpenings(ctx, tx, id, v, term.ActorID, prior); err != nil {
					return err
				}
			}
		}
		if v.ID == 0 {
			if _, err = room.WithContext(ctx).
				Where(room.ID.Eq(v.RoomID)).
				UpdateSimple(room.IsActive.Value(false)); err != nil {
				return err
			}
		}
		if op.Action == "" {
			return nil
		}
		result := rentbill.Result{TenantID: id}
		if v.ID == 0 && op.Action == "check-in" {
			lease := *v
			lease.ID = id
			book := &rentbill.Book{Lease: &lease}
			if err := book.IssueFirstBill(op, tx.UnderlyingDB().NowFunc()); err != nil {
				return err
			}
			mutation := rentbill.Mutation{
				Scope:   rentbill.Scope{Owner: accountID, UnitID: v.UnitID, TenantID: id, RoomID: v.RoomID},
				ActorID: op.ActorID, Action: op.Action, RequestID: op.RequestID, Digest: op.Digest,
			}
			if err := (&BookRepository{q: tx}).persist(ctx, book, mutation, nil, &result); err != nil {
				return err
			}
		}
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return tx.BillingOperation.WithContext(ctx).Create(&models.BillingOperation{
			Action:     op.Action,
			ActorID:    op.ActorID,
			RequestID:  op.RequestID,
			Digest:     op.Digest,
			TenantID:   id,
			ResultJSON: string(data),
		})
	})
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, accountID, v.UnitID, id)
}

func toDomainTenant(record *models.Tenant) (*domaintenant.Tenant, error) {
	if record.Room == nil {
		return nil, domaintenant.ErrNotFound
	}
	v := &domaintenant.Tenant{
		ID:             record.ID,
		Version:        record.Version,
		RoomID:         record.RoomID,
		UnitID:         record.Room.UnitID,
		RoomNo:         record.Room.RoomNo,
		Floor:          record.Room.Floor,
		Name:           record.Name,
		Phone:          record.Phone,
		StartDate:      record.StartDate,
		EndDate:        record.EndDate,
		MonthlyRent:    record.MonthlyRent,
		Deposit:        record.Deposit,
		DepositMonths:  record.DepositMonths,
		LastRentDate:   record.LastRentDate,
		Remark:         record.Remark,
		CheckoutDate:   record.CheckoutDate,
		Refund:         record.Refund,
		CheckoutRemark: record.CheckoutRemark,
	}
	if err := json.Unmarshal([]byte(record.RenewalsJSON), &v.Renewals); err != nil {
		return nil, err
	}
	if err := loadTerms(record, v); err != nil {
		return nil, err
	}
	return v, nil
}

func loadTerms(record *models.Tenant, v *domaintenant.Tenant) error {
	sort.Slice(
		record.Terms,
		func(i, j int) bool { return record.Terms[i].EffectiveFrom < record.Terms[j].EffectiveFrom },
	)
	for _, term := range record.Terms {
		value := domaintenant.Term{
			EffectiveFrom: term.EffectiveFrom,
			MonthlyRent:   term.MonthlyRent,
			PaymentMonths: term.PaymentMonths,
			PaymentFrom:   term.PaymentFrom,
			ActorID:       term.ActorID,
			Reason:        term.Reason,
		}
		if err := json.Unmarshal([]byte(term.ItemsJSON), &value.Items); err != nil {
			return err
		}
		v.Terms = append(v.Terms, value)
	}
	return nil
}

func (r *TenantRepository) CountExpiring(
	ctx context.Context,
	accountID string,
	unitID int,
	until string,
) (int, error) {
	t := r.q.Tenant
	count, err := r.scoped(ctx, accountID, unitID).
		Where(t.CheckoutDate.IsNull(), t.EndDate.Lte(until)).
		Count()
	return int(count), err
}
