package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gen"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	domainmeteritem "github.com/superwhys/rent-manager/internal/domain/meteritem"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domaintenant "github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

type RoomRepository struct {
	q *query.Query
}

func NewRoomRepository(db *gorm.DB) *RoomRepository {
	return &RoomRepository{q: query.Use(db)}
}

func (r *RoomRepository) Create(
	ctx context.Context,
	accountID string,
	room *domainroom.Room,
) (*domainroom.Room, error) {
	record := &models.Room{
		RoomNo:     room.RoomNo,
		Floor:      room.Floor,
		Price:      room.Price,
		Size:       room.Size,
		UnitID:     room.UnitID,
		RoomTypeID: room.RoomTypeID,
		IsActive:   &room.IsActive,
	}
	err := query.Use(r.q.UnderlyingDB().WithContext(ctx)).Transaction(func(tx *query.Query) error {
		if err := validateRoomWrite(ctx, tx, accountID, room); err != nil {
			return err
		}
		if err := checkRoomNumber(ctx, tx, room.UnitID, room.RoomNo, 0); err != nil {
			return err
		}
		if err := tx.Room.WithContext(ctx).Create(record); err != nil {
			return err
		}
		return replaceRoomMeterItems(ctx, tx, record.ID, room.MeterItemIDs)
	})
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, accountID, record.ID)
}

func (r *RoomRepository) Get(
	ctx context.Context,
	accountID string,
	id int,
) (*domainroom.Room, error) {
	room := r.q.Room
	record, err := room.WithContext(ctx).
		Where(room.ID.Eq(id), room.DeletedAt.IsNull(), r.roomAccountPredicate(ctx, accountID)).
		Preload(room.MeterItems).
		Take()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainroom.ErrNotFound
		}
		return nil, err
	}
	result := toDomainRoom(record)
	if err := r.markTenancies(ctx, []*domainroom.Room{result}, false); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *RoomRepository) GetByID(ctx context.Context, id int) (*domainroom.Room, error) {
	room := r.q.Room
	record, err := room.WithContext(ctx).
		Where(room.ID.Eq(id), room.DeletedAt.IsNull()).
		Preload(room.MeterItems).
		Take()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainroom.ErrNotFound
		}
		return nil, err
	}
	result := toDomainRoom(record)
	if err := r.markTenancies(ctx, []*domainroom.Room{result}, false); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *RoomRepository) List(
	ctx context.Context,
	accountID string,
	params domainroom.ListQuery,
) ([]*domainroom.Room, error) {
	room := r.q.Room
	q := r.queryRooms(ctx, accountID, params)
	if !params.SkipMeterItems {
		q = q.Preload(room.MeterItems)
	}
	if params.Limit > 0 {
		q = q.Limit(params.Limit)
	}
	if params.Offset > 0 {
		q = q.Offset(params.Offset)
	}
	records, err := q.Order(room.ID.Desc()).Find()
	if err != nil {
		return nil, err
	}
	result := toDomainRooms(records)
	if params.IncludeTenancy {
		if err := r.markTenancies(ctx, result, params.IncludeDeposit); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// 按授权附带押付约定，房间卡片不加载租客身份与联系方式。
func (r *RoomRepository) markTenancies(
	ctx context.Context,
	rooms []*domainroom.Room,
	includeDeposit bool,
) error {
	if len(rooms) == 0 {
		return nil
	}
	ids := make([]int, len(rooms))
	byID := make(map[int]*domainroom.Room, len(rooms))
	for i, room := range rooms {
		ids[i] = room.ID
		byID[room.ID] = room
	}
	t := r.q.Tenant
	records, err := t.WithContext(ctx).
		Where(t.RoomID.In(ids...), t.CheckoutDate.IsNull()).
		Preload(t.Terms).
		Find()
	if err != nil {
		return err
	}
	today := domaintenant.Today()
	for _, record := range records {
		r := byID[record.RoomID]
		r.HasTenant = true
		if includeDeposit {
			r.DepositAmount = &record.Deposit
			r.DepositMonths = record.DepositMonths
		}
		v := &domaintenant.Tenant{
			StartDate:   record.StartDate,
			EndDate:     record.EndDate,
			MonthlyRent: record.MonthlyRent,
		}
		if err := json.Unmarshal([]byte(record.RenewalsJSON), &v.Renewals); err != nil {
			return err
		}
		if err := loadTerms(record, v); err != nil {
			return err
		}
		term := v.TermAt(today)
		r.CurrentRent = &term.MonthlyRent
		for _, next := range v.Terms {
			if next.EffectiveFrom > today && next.MonthlyRent != term.MonthlyRent {
				r.FutureRent = &next.MonthlyRent
				r.FutureRentDate = next.EffectiveFrom
				break
			}
		}
		r.PaymentMonths = v.PaymentMonthsAt(today)
		r.NextRentDate, r.NextReadingDate = v.NextDates(domaintenant.DayAfter(today))
	}
	return nil
}

func (r *RoomRepository) Count(
	ctx context.Context,
	accountID string,
	params domainroom.ListQuery,
) (int, error) {
	count, err := r.queryRooms(ctx, accountID, params).Count()
	return int(count), err
}

func (r *RoomRepository) queryRooms(
	ctx context.Context,
	accountID string,
	params domainroom.ListQuery,
) query.IRoomDo {
	room := r.q.Room
	q := room.WithContext(ctx).
		Where(room.UnitID.Eq(params.UnitID), room.DeletedAt.IsNull(), r.roomAccountPredicate(ctx, accountID))
	if params.RoomNo != "" {
		q = q.Where(contains(room.RoomNo, params.RoomNo))
	}
	if params.RoomTypeID > 0 {
		q = q.Where(room.RoomTypeID.Eq(params.RoomTypeID))
	}
	if params.IsActive != nil {
		q = q.Where(room.IsActive.Is(*params.IsActive))
	}
	return q
}

func (r *RoomRepository) roomAccountPredicate(ctx context.Context, accountID string) gen.Condition {
	unit := r.q.Unit
	return gen.Exists(unit.WithContext(ctx).Where(
		unit.ID.EqCol(r.q.Room.UnitID),
		unit.AccountID.Eq(accountID),
		unit.DeletedAt.IsNull(),
	))
}

func (r *RoomRepository) Update(
	ctx context.Context,
	accountID string,
	originalUnitID int,
	room *domainroom.Room,
) (*domainroom.Room, error) {
	err := query.Use(r.q.UnderlyingDB().WithContext(ctx)).Transaction(func(tx *query.Query) error {
		if err := validateRoomWrite(ctx, tx, accountID, room); err != nil {
			return err
		}
		repo := &RoomRepository{q: tx}
		r := tx.Room
		target := r.WithContext(ctx).
			Where(r.ID.Eq(room.ID), r.UnitID.Eq(originalUnitID), r.DeletedAt.IsNull(),
				repo.roomAccountPredicate(ctx, accountID))
		current, err := target.Clauses(clause.Locking{Strength: "UPDATE"}).Take()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domainroom.ErrNotFound
		}
		if err != nil {
			return err
		}
		if current.UnitID != room.UnitID {
			if err := checkRoomHistory(ctx, tx, room.ID); err != nil {
				return err
			}
		}
		if current.RoomNo != room.RoomNo || current.UnitID != room.UnitID {
			if err := checkRoomNumber(ctx, tx, room.UnitID, room.RoomNo, room.ID); err != nil {
				return err
			}
		}
		if room.IsActive != *current.IsActive || current.Price != room.Price {
			t := tx.Tenant
			count, err := t.WithContext(ctx).
				Where(t.RoomID.Eq(room.ID), t.CheckoutDate.IsNull()).
				Count()
			if err != nil {
				return err
			}
			if count > 0 {
				return domainroom.ErrHasTenant
			}
		}
		_, err = r.WithContext(ctx).
			Where(r.ID.Eq(room.ID), r.DeletedAt.IsNull(), repo.roomAccountPredicate(ctx, accountID)).
			UpdateSimple(
				r.RoomNo.Value(room.RoomNo),
				r.Floor.Value(room.Floor),
				r.Price.Value(room.Price),
				r.Size.Value(room.Size),
				r.UnitID.Value(room.UnitID),
				r.RoomTypeID.Value(room.RoomTypeID),
				r.IsActive.Value(room.IsActive),
			)
		if err != nil {
			return err
		}
		return replaceRoomMeterItems(ctx, tx, room.ID, room.MeterItemIDs)
	})
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, accountID, room.ID)
}

func (r *RoomRepository) Delete(ctx context.Context, accountID string, unitID, id int) error {
	return query.Use(r.q.UnderlyingDB().WithContext(ctx)).Transaction(func(tx *query.Query) error {
		room := tx.Room
		if _, err := accountRooms(
			ctx,
			tx,
			accountID,
		).Where(room.ID.Eq(id), room.UnitID.Eq(unitID)).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Take(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domainroom.ErrNotFound
			}
			return err
		}
		if err := checkRoomHistory(ctx, tx, id); err != nil {
			return err
		}
		_, err := room.WithContext(ctx).
			Where(room.ID.Eq(id)).
			UpdateSimple(room.DeletedAt.Value(time.Now()), room.IsActive.Value(false))
		return err
	})
}

func checkRoomNumber(
	ctx context.Context,
	q *query.Query,
	unitID int,
	number string,
	except int,
) error {
	r := q.Room
	count, err := r.WithContext(ctx).
		Where(r.UnitID.Eq(unitID), r.ID.Neq(except), r.RoomNo.Eq(number), r.DeletedAt.IsNull()).
		Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return domainroom.ErrDuplicateNumber
	}
	return nil
}

func checkRoomHistory(ctx context.Context, tx *query.Query, id int) error {
	t, b, m := tx.Tenant, tx.RentBill, tx.MeterReading
	tenants, err := t.WithContext(ctx).Where(t.RoomID.Eq(id)).Count()
	if err != nil {
		return err
	}
	bills, err := b.WithContext(ctx).Where(b.RoomID.Eq(id), b.DeletedAt.IsNull()).Count()
	if err != nil {
		return err
	}
	readings, err := m.WithContext(ctx).Where(m.RoomID.Eq(id), m.DeletedAt.IsNull()).Count()
	if err != nil {
		return err
	}
	if tenants+bills+readings > 0 {
		return domainroom.ErrHasHistory
	}
	return nil
}

// 同一房源的房号分配串行执行，软删除的房号可以再次使用。
func validateRoomWrite(
	ctx context.Context,
	tx *query.Query,
	accountID string,
	room *domainroom.Room,
) error {
	unit, rt := tx.Unit, tx.RoomType
	if _, err := unit.WithContext(ctx).Select(unit.ID).
		Where(unit.ID.Eq(room.UnitID), unit.AccountID.Eq(accountID), unit.DeletedAt.IsNull()).
		Clauses(clause.Locking{Strength: "UPDATE"}).Take(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domainroom.ErrUnitRequired
		}
		return err
	}
	if _, err := rt.WithContext(ctx).Select(rt.ID).
		Where(rt.ID.Eq(room.RoomTypeID), rt.AccountID.Eq(accountID), rt.DeletedAt.IsNull()).
		Clauses(clause.Locking{Strength: "UPDATE"}).Take(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domainroom.ErrRoomTypeRequired
		}
		return err
	}
	if err := lockMeterItems(
		ctx,
		tx,
		accountID,
		room.MeterItemIDs,
		domainroom.ErrMeterItemNotFound,
	); err != nil {
		return err
	}
	return validateByteLength(255, room.RoomNo)
}

func replaceRoomMeterItems(ctx context.Context, q *query.Query, roomID int, ids []int) error {
	item := q.RoomMeterItem
	if _, err := item.WithContext(ctx).Where(item.RoomID.Eq(roomID)).Delete(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	records := make([]*models.RoomMeterItem, 0, len(ids))
	for _, id := range ids {
		records = append(records, &models.RoomMeterItem{RoomID: roomID, MeterItemID: id})
	}
	return item.WithContext(ctx).Create(records...)
}

func toDomainRoom(record *models.Room) *domainroom.Room {
	room := &domainroom.Room{
		ID:         record.ID,
		RoomNo:     record.RoomNo,
		Floor:      record.Floor,
		Price:      record.Price,
		Size:       record.Size,
		UnitID:     record.UnitID,
		RoomTypeID: record.RoomTypeID,
		IsActive:   *record.IsActive,
		CreatedAt:  record.CreatedAt,
		UpdatedAt:  record.UpdatedAt,
	}
	if record.MeterItems != nil {
		room.MeterItems = make([]*domainmeteritem.MeterItem, 0, len(record.MeterItems))
		room.MeterItemIDs = make([]int, 0, len(record.MeterItems))
		for _, item := range record.MeterItems {
			room.MeterItemIDs = append(room.MeterItemIDs, item.ID)
			room.MeterItems = append(room.MeterItems, toDomainMeterItem(item))
		}
	}
	return room
}

func toDomainRooms(records []*models.Room) []*domainroom.Room {
	rooms := make([]*domainroom.Room, 0, len(records))
	for _, record := range records {
		rooms = append(rooms, toDomainRoom(record))
	}
	return rooms
}
