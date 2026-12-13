package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gen"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	domainrentbill "github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

// RentBillRepository 提供租金账单的 GORM 持久化实现。
type RentBillRepository struct {
	q *query.Query
}

// NewRentBillRepository 创建租金账单仓储。
func NewRentBillRepository(client *gorm.DB) *RentBillRepository {
	return &RentBillRepository{q: query.Use(client)}
}

// Create 创建账号名下房间的租金账单。
func (r *RentBillRepository) Create(
	ctx context.Context,
	accountID string,
	bill *domainrentbill.RentBill,
) (*domainrentbill.RentBill, error) {
	if err := r.ensureRentBillRoomInAccount(ctx, accountID, bill.RoomID); err != nil {
		return nil, err
	}
	record, err := r.createRentBillRecord(ctx, r.q, bill)
	if err != nil {
		if isConstraintError(err) {
			return nil, domainrentbill.ErrAlreadyExists
		}
		return nil, err
	}
	return r.Get(ctx, accountID, record.ID)
}

// Get 获取账号名下指定租金账单。
func (r *RentBillRepository) Get(
	ctx context.Context,
	accountID string,
	id int,
) (*domainrentbill.RentBill, error) {
	record, err := r.q.RentBill.WithContext(ctx).
		Preload(r.q.RentBill.Items).
		Where(
			r.q.RentBill.ID.Eq(id),
			r.q.RentBill.DeletedAt.IsNull(),
			gen.Columns{
				r.q.RentBill.RoomID,
			}.In(accountRooms(ctx, r.q, accountID).Select(r.q.Room.ID)),
		).
		Take()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainrentbill.ErrNotFound
		}
		return nil, err
	}
	return toDomainRentBill(record)
}

// GetByID 获取指定租金账单，不做账号归属过滤。
func (r *RentBillRepository) GetByID(
	ctx context.Context,
	id int,
) (*domainrentbill.RentBill, error) {
	record, err := r.q.RentBill.WithContext(ctx).
		Where(r.q.RentBill.ID.Eq(id), r.q.RentBill.DeletedAt.IsNull()).
		Take()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainrentbill.ErrNotFound
		}
		return nil, err
	}
	return toDomainRentBill(record)
}

// GetByRoomPeriod 获取账号名下房间指定月份的租金账单。
func (r *RentBillRepository) GetByRoomPeriod(
	ctx context.Context,
	accountID string,
	roomID int,
	periodMonth string,
) (*domainrentbill.RentBill, error) {
	record, err := r.q.RentBill.WithContext(ctx).
		Where(
			r.q.RentBill.RoomID.Eq(roomID),
			r.q.RentBill.TenantID.Eq(0),
			r.q.RentBill.PeriodMonth.Eq(periodMonth),
			r.q.RentBill.DeletedAt.IsNull(),
			gen.Columns{
				r.q.RentBill.RoomID,
			}.In(accountRooms(ctx, r.q, accountID).Select(r.q.Room.ID)),
		).
		Take()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainrentbill.ErrNotFound
		}
		return nil, err
	}
	return toDomainRentBill(record)
}

// List 查询账号名下的租金账单列表。
func (r *RentBillRepository) List(
	ctx context.Context,
	accountID string,
	query domainrentbill.ListQuery,
) ([]*domainrentbill.RentBill, error) {
	q := r.queryRentBills(ctx, accountID, query)
	if query.SummaryOnly {
		q = q.Omit(
			r.q.RentBill.MeterReadingsJSON,
			r.q.RentBill.FixedItemsJSON,
			r.q.RentBill.FollowUpsJSON,
		)
	}
	if query.Limit > 0 {
		q = q.Limit(query.Limit)
	}
	if query.Offset > 0 {
		q = q.Offset(query.Offset)
	}
	records, err := q.Order(r.q.RentBill.ScheduledDate.Desc(), r.q.RentBill.PeriodMonth.Desc(), r.q.RentBill.ID.Desc()).
		Find()
	if err != nil {
		return nil, err
	}
	return toDomainRentBills(records)
}

// SaveGeneratedBills 事务性保存生成的账单：新增、刷新待付账单、跳过已支付或已取消账单。
func (r *RentBillRepository) SaveGeneratedBills(
	ctx context.Context,
	accountID string,
	unitID int,
	bills []*domainrentbill.RentBill,
) (*domainrentbill.SaveGeneratedBillsResult, error) {
	if len(bills) == 0 {
		return nil, domainrentbill.ErrBillsRequired
	}
	roomIDs := make([]int, len(bills))
	for i, bill := range bills {
		roomIDs[i] = bill.RoomID
	}
	slices.Sort(roomIDs)
	roomIDs = slices.Compact(roomIDs)

	result := &domainrentbill.SaveGeneratedBillsResult{
		Saved:   make([]*domainrentbill.RentBill, 0, len(bills)),
		Skipped: make([]*domainrentbill.RentBill, 0),
	}
	err := query.Use(r.q.UnderlyingDB().WithContext(ctx)).
		Transaction(func(client *query.Query) error {
			// 与移动和删除房间使用相同的行锁，整批账单只写入已授权的房源。
			room := client.Room
			locked, err := accountRooms(ctx, client, accountID).Select(room.ID).
				Where(room.UnitID.Eq(unitID), room.ID.In(roomIDs...)).
				Order(room.ID.Asc()).Clauses(clause.Locking{Strength: "UPDATE"}).Find()
			if err != nil {
				return err
			}
			if len(locked) != len(roomIDs) {
				return domainrentbill.ErrRoomNotFound
			}
			if err := rejectLeaseRoom(ctx, client, roomIDs...); err != nil {
				return err
			}
			for _, bill := range bills {
				if bill.TenantID != 0 {
					return domainrentbill.ErrBillChanged
				}
				record, err := client.RentBill.WithContext(ctx).
					Clauses(clause.Locking{Strength: "UPDATE"}).
					Where(
						client.RentBill.RoomID.Eq(bill.RoomID),
						client.RentBill.TenantID.Eq(0),
						client.RentBill.PeriodMonth.Eq(bill.PeriodMonth),
						client.RentBill.DeletedAt.IsNull(),
					).
					Take()
				if err != nil {
					if !errors.Is(err, gorm.ErrRecordNotFound) {
						return err
					}
					created, err := r.createRentBillRecord(ctx, client, bill)
					if err != nil {
						if isConstraintError(err) {
							return domainrentbill.ErrAlreadyExists
						}
						return err
					}
					createdBill, err := toDomainRentBill(created)
					if err != nil {
						return err
					}
					result.Saved = append(result.Saved, createdBill)
					continue
				}

				if record.Status != domainrentbill.StatusUnpaid {
					skippedBill, err := toDomainRentBill(record)
					if err != nil {
						return err
					}
					result.Skipped = append(result.Skipped, skippedBill)
					continue
				}
				err = r.updateRentBillRecord(
					client.RentBill.WithContext(ctx).Where(client.RentBill.ID.Eq(record.ID)),
					bill,
				)
				if err != nil {
					if isConstraintError(err) {
						return domainrentbill.ErrAlreadyExists
					}
					return err
				}
				updated, err := client.RentBill.WithContext(ctx).
					Where(client.RentBill.ID.Eq(record.ID)).
					Take()
				if err != nil {
					return err
				}

				updatedBill, err := toDomainRentBill(updated)
				if err != nil {
					return err
				}
				result.Saved = append(result.Saved, updatedBill)
			}

			return nil
		})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// SetStatus 只结算仍为待收且金额未变的账单，保留并发重新生成的费用及快照。
func (r *RentBillRepository) SetStatus(
	ctx context.Context,
	accountID string,
	bill *domainrentbill.RentBill,
) (*domainrentbill.RentBill, error) {
	if bill.Status != domainrentbill.StatusPaid && bill.Status != domainrentbill.StatusCancelled {
		return nil, domainrentbill.ErrInvalidStatus
	}
	m := r.q.RentBill
	target := m.WithContext(ctx).
		Where(m.ID.Eq(bill.ID), m.TenantID.Eq(0), m.RoomID.Eq(bill.RoomID), m.DeletedAt.IsNull(),
			m.Status.Eq(domainrentbill.StatusUnpaid), m.TotalAmount.Eq(bill.TotalAmount),
			gen.Columns{m.RoomID}.In(accountRooms(ctx, r.q, accountID).Select(r.q.Room.ID)))
	var result gen.ResultInfo
	var err error
	if bill.Status == domainrentbill.StatusPaid {
		if bill.PaidAt == nil {
			return nil, domainrentbill.ErrPaidAtRequired
		}
		result, err = target.UpdateSimple(m.Status.Value(bill.Status), m.PaidAt.Value(*bill.PaidAt))
	} else {
		result, err = target.Select(m.Status, m.Remark).
			Updates(&models.RentBill{Status: bill.Status, Remark: bill.Remark})
	}
	if err != nil {
		return nil, err
	}
	if result.RowsAffected != 1 {
		return nil, domainrentbill.ErrBillChanged
	}
	return r.Get(ctx, accountID, bill.ID)
}

// Update 更新账号名下指定租金账单。
func (r *RentBillRepository) Update(
	ctx context.Context,
	accountID string,
	bill *domainrentbill.RentBill,
) (*domainrentbill.RentBill, error) {
	if err := r.ensureRentBillRoomInAccount(ctx, accountID, bill.RoomID); err != nil {
		return nil, err
	}
	m := r.q.RentBill
	q := m.WithContext(ctx).Where(m.ID.Eq(bill.ID), m.TenantID.Eq(0), m.DeletedAt.IsNull(),
		gen.Columns{m.RoomID}.In(accountRooms(ctx, r.q, accountID).Select(r.q.Room.ID)))
	if err := r.updateRentBillRecord(q, bill); err != nil {
		return nil, err
	}
	return r.Get(ctx, accountID, bill.ID)
}

// Delete 软删除账号名下指定租金账单。
func (r *RentBillRepository) Delete(ctx context.Context, accountID string, id int) error {
	result, err := r.q.RentBill.WithContext(ctx).
		Where(
			r.q.RentBill.TenantID.Eq(0),
			r.q.RentBill.ID.Eq(id),
			r.q.RentBill.DeletedAt.IsNull(),
			gen.Columns{
				r.q.RentBill.RoomID,
			}.In(accountRooms(ctx, r.q, accountID).Select(r.q.Room.ID)),
		).
		Update(r.q.RentBill.DeletedAt, time.Now())
	if err != nil {
		return err
	}
	if result.RowsAffected == 0 {
		return domainrentbill.ErrNotFound
	}
	return nil
}

func (r *RentBillRepository) createRentBillRecord(
	ctx context.Context,
	client *query.Query,
	bill *domainrentbill.RentBill,
) (*models.RentBill, error) {
	if bill.TenantID != 0 {
		return nil, domainrentbill.ErrBillChanged
	}
	record, err := toModelRentBill(bill)
	if err != nil {
		return nil, err
	}
	if err := client.RentBill.WithContext(ctx).Create(record); err != nil {
		return nil, err
	}
	return record, nil
}

func (r *RentBillRepository) updateRentBillRecord(
	q query.IRentBillDo,
	bill *domainrentbill.RentBill,
) error {
	m := r.q.RentBill
	record, err := toModelRentBill(bill)
	if err != nil {
		return err
	}
	result, err := q.Select(
		m.RoomID,
		m.PeriodMonth,
		m.BaseRent,
		m.MeterFee,
		m.MeterReadingsJSON,
		m.FixedFee,
		m.FixedItemsJSON,
		m.TotalAmount,
		m.Status,
		m.PaidAt,
		m.Remark,
	).Updates(record)
	if err != nil {
		if isConstraintError(err) {
			return domainrentbill.ErrAlreadyExists
		}
		return err
	}
	if result.RowsAffected == 0 {
		count, err := q.Count()
		if err != nil {
			return err
		}
		if count == 0 {
			return domainrentbill.ErrNotFound
		}
	}
	return nil
}

func toModelRentBill(bill *domainrentbill.RentBill) (*models.RentBill, error) {
	var readingsJSON *string
	if bill.MeterReadings != nil {
		data, err := json.Marshal(bill.MeterReadings)
		if err != nil {
			return nil, fmt.Errorf("账单抄表快照编码失败: %w", err)
		}
		encoded := string(data)
		readingsJSON = &encoded
	}
	var fixedItemsJSON *string
	if bill.FixedItems != nil {
		data, err := json.Marshal(bill.FixedItems)
		if err != nil {
			return nil, fmt.Errorf("账单固定费用快照编码失败: %w", err)
		}
		encoded := string(data)
		fixedItemsJSON = &encoded
	}
	var history *string
	if len(bill.FollowUps) > 0 {
		raw, err := json.Marshal(bill.FollowUps)
		if err != nil {
			return nil, err
		}
		history = new(string(raw))
	}
	return &models.RentBill{
		PaymentMonths:     bill.PaymentMonths,
		FollowUpsJSON:     history,
		TenantID:          bill.TenantID,
		RoomNo:            bill.RoomNo,
		Version:           bill.Version,
		ScheduledDate:     bill.ScheduledDate,
		DueDate:           bill.DueDate,
		NotifiedDate:      bill.NotifiedDate,
		Settled:           bill.Settled,
		ReplacesID:        bill.ReplacesID,
		FollowUpDate:      bill.FollowUpDate,
		FollowUp:          bill.FollowUp,
		RoomID:            bill.RoomID,
		PeriodMonth:       bill.PeriodMonth,
		BaseRent:          bill.BaseRent,
		MeterFee:          bill.MeterFee,
		MeterReadingsJSON: readingsJSON,
		FixedFee:          bill.FixedFee,
		FixedItemsJSON:    fixedItemsJSON,
		TotalAmount:       bill.TotalAmount,
		Status:            bill.Status,
		PaidAt:            bill.PaidAt,
		Remark:            bill.Remark,
	}, nil
}

// queryRentBills 构建带账号归属约束的租金账单查询。
func (r *RentBillRepository) queryRentBills(
	ctx context.Context,
	accountID string,
	params domainrentbill.ListQuery,
) query.IRentBillDo {
	rooms := accountRooms(ctx, r.q, accountID)
	if params.UnitID > 0 {
		rooms = rooms.Where(r.q.Room.UnitID.Eq(params.UnitID))
	}
	q := r.q.RentBill.WithContext(ctx).Where(
		r.q.RentBill.DeletedAt.IsNull(),
		gen.Columns{r.q.RentBill.RoomID}.In(rooms.Select(r.q.Room.ID)),
	)

	if params.RoomID > 0 {
		q = q.Where(r.q.RentBill.RoomID.Eq(params.RoomID))
	}
	if params.FeeKind != "" {
		m := r.q.BillItem
		items := m.WithContext(ctx).Where(m.Kind.Eq(params.FeeKind)).Select(m.BillID)
		q = q.Where(gen.Columns{r.q.RentBill.ID}.In(items))
	}
	if params.TenantID > 0 {
		q = q.Where(r.q.RentBill.TenantID.Eq(params.TenantID))
	}
	if params.FromDate != "" {
		q = q.Where(r.q.RentBill.ScheduledDate.Gte(params.FromDate))
	}
	if params.ToDate != "" {
		q = q.Where(r.q.RentBill.ScheduledDate.Lte(params.ToDate))
	}
	if params.PeriodMonth != "" {
		q = q.Where(r.q.RentBill.PeriodMonth.Eq(params.PeriodMonth))
	}
	if params.PeriodMonthFrom != "" {
		q = q.Where(r.q.RentBill.PeriodMonth.Gte(params.PeriodMonthFrom))
	}
	if params.PeriodMonthTo != "" {
		q = q.Where(r.q.RentBill.PeriodMonth.Lte(params.PeriodMonthTo))
	}
	if params.Status != "" {
		q = q.Where(r.q.RentBill.Status.Eq(params.Status))
	}
	return q
}

// ensureRentBillRoomInAccount 确认账单房间属于当前账号。
func (r *RentBillRepository) ensureRentBillRoomInAccount(
	ctx context.Context,
	accountID string,
	roomID int,
) error {
	count, err := accountRooms(ctx, r.q, accountID).Where(r.q.Room.ID.Eq(roomID)).Count()
	if err != nil {
		return err
	}
	if count == 0 {
		return domainrentbill.ErrRoomNotFound
	}
	return rejectLeaseRoom(ctx, r.q, roomID)
}

// toDomainRentBill 将 GORM 租金账单转换为领域对象。
func toDomainRentBill(record *models.RentBill) (*domainrentbill.RentBill, error) {
	var readings []domainrentbill.MeterReadingSnapshot
	if record.MeterReadingsJSON != nil {
		if err := json.Unmarshal([]byte(*record.MeterReadingsJSON), &readings); err != nil {
			return nil, fmt.Errorf("账单抄表快照解码失败: %w", err)
		}
	}
	var fixedItems []domainrentbill.FixedItemSnapshot
	if record.FixedItemsJSON != nil {
		if err := json.Unmarshal([]byte(*record.FixedItemsJSON), &fixedItems); err != nil {
			return nil, fmt.Errorf("账单固定费用快照解码失败: %w", err)
		}
	}
	items, err := decodeBillItems(record.Items)
	if err != nil {
		return nil, err
	}
	var history []domainrentbill.FollowUp
	if record.FollowUpsJSON != nil {
		if err := json.Unmarshal([]byte(*record.FollowUpsJSON), &history); err != nil {
			return nil, err
		}
	}
	return &domainrentbill.RentBill{
		PaymentMonths: record.PaymentMonths,
		FollowUps:     history,
		TenantID:      record.TenantID,
		RoomNo:        record.RoomNo,
		Version:       record.Version,
		ScheduledDate: record.ScheduledDate,
		DueDate:       record.DueDate,
		NotifiedDate:  record.NotifiedDate,
		Settled:       record.Settled,
		ReplacesID:    record.ReplacesID,
		FollowUpDate:  record.FollowUpDate,
		FollowUp:      record.FollowUp,
		Items:         items,
		ID:            record.ID,
		RoomID:        record.RoomID,
		PeriodMonth:   record.PeriodMonth,
		BaseRent:      record.BaseRent,
		MeterFee:      record.MeterFee,
		MeterReadings: readings,
		FixedFee:      record.FixedFee,
		FixedItems:    fixedItems,
		TotalAmount:   record.TotalAmount,
		Status:        record.Status,
		PaidAt:        record.PaidAt,
		Remark:        record.Remark,
		CreatedAt:     record.CreatedAt,
		UpdatedAt:     record.UpdatedAt,
		DeletedAt:     record.DeletedAt,
	}, nil
}

// toDomainRentBills 将 GORM 租金账单列表转换为领域对象列表。
func toDomainRentBills(records []*models.RentBill) ([]*domainrentbill.RentBill, error) {
	bills := make([]*domainrentbill.RentBill, 0, len(records))
	for _, record := range records {
		bill, err := toDomainRentBill(record)
		if err != nil {
			return nil, err
		}
		bills = append(bills, bill)
	}
	return bills, nil
}

// MonthlyCash counts only cash allocations to bills, including corrections
// at the original receipt date and refunds on the day money leaves.
func (r *RentBillRepository) MonthlyCash(
	ctx context.Context,
	owner string,
	unitID int,
	month string,
) (int, error) {
	begin, err := time.ParseInLocation("2006-01", month, time.FixedZone("Asia/Shanghai", 8*60*60))
	if err != nil {
		return 0, err
	}
	m := r.q.Payment
	rooms := accountRooms(ctx, r.q, owner).Where(r.q.Room.UnitID.Eq(unitID)).Select(r.q.Room.ID)
	rows, err := m.WithContext(ctx).
		Where(gen.Columns{m.RoomID}.In(rooms), m.OccurredAt.Gte(begin), m.OccurredAt.Lt(begin.AddDate(0, 1, 0))).
		Preload(m.Allocations).
		Find()
	if err != nil {
		return 0, err
	}
	total := 0
	for _, row := range rows {
		income, _ := toPayment(row).Cash()
		total += income
	}
	return total, nil
}

// The old room-month repository cannot change any lease-backed record. Lease
// postings must go through the room lock and revision check in BookRepository.
func rejectLeaseRoom(ctx context.Context, q *query.Query, ids ...int) error {
	m := q.Tenant
	count, err := m.WithContext(ctx).Where(m.RoomID.In(ids...)).Count()
	if err != nil {
		return err
	}
	if count != 0 {
		return domainrentbill.ErrBillChanged
	}
	return nil
}
