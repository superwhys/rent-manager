package mysql

import (
	"context"
	"encoding/json"

	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
)

// A preview uses negative local IDs so that an offset can target a new bill
// in the same transaction. Resolve them before inserting any allocation.
func (r *BookRepository) persist(
	ctx context.Context,
	b *rentbill.Book,
	op rentbill.Mutation,
	versions map[int]int,
	result *rentbill.Result,
) error {
	q := r.q
	for _, point := range b.Points {
		if point.ID > 0 {
			continue
		}
		if point.Kind == meterreading.Opening && point.Date == b.Lease.StartDate {
			prior, err := (&TenantRepository{q: q}).Previous(ctx, op.Owner, b.Lease)
			if err != nil {
				return err
			}
			if err := meterreading.ConnectOpening(&point, prior); err != nil {
				return err
			}
		}
		row := pointRecord(op.RoomID, op.TenantID, point)
		if err := q.MeterReading.WithContext(ctx).Create(row); err != nil {
			return err
		}
		if point.Kind == meterreading.Closing && !pairedOpening(b.Following, point.ItemID) {
			if err := r.linkFollowingOpening(ctx, op.Owner, b.Lease, row); err != nil {
				return err
			}
		}
		result.PointIDs = append(result.PointIDs, row.ID)
		for _, bill := range b.Bills {
			for _, item := range bill.Items {
				for _, change := range item.Adjustments {
					if snap := change.Basis; snap != nil && snap.Reading != nil &&
						snap.Reading.PointID == 0 &&
						snap.ItemID == point.ItemID &&
						snap.DueDate == point.Date {
						snap.Reading.PointID = row.ID
					}
				}
				snap := &item.Original
				if snap.Reading == nil || snap.Reading.PointID != 0 ||
					snap.ItemID != point.ItemID ||
					snap.DueDate != point.Date {
					continue
				}
				snap.Reading.PointID = row.ID
				for i, reading := range bill.MeterReadings {
					if reading.ID == 0 && reading.MeterItem.ID == point.ItemID {
						bill.MeterReadings[i].ID = row.ID
					}
				}
			}
		}
	}
	for _, review := range b.Reviews {
		if review.ID == 0 {
			data, err := json.Marshal(review.Points)
			if err != nil {
				return err
			}
			if err := q.MeterReview.WithContext(ctx).
				Create(&models.MeterReview{ActorID: op.ActorID, TenantID: op.TenantID, PointsJSON: string(data)}); err != nil {
				return err
			}
		} else if review.ResolvedAt != nil {
			m := q.MeterReview
			if _, err := m.WithContext(ctx).
				Where(m.ID.Eq(review.ID), m.TenantID.Eq(op.TenantID)).
				UpdateSimple(m.ResolvedAt.Value(*review.ResolvedAt)); err != nil {
				return err
			}
		}
	}
	billIDs := map[int]int{}
	itemIDs := map[[2]int]int{}
	for _, bill := range b.Bills {
		if versions[bill.ID] == bill.Version {
			continue
		}
		ref := bill.ID
		key := rentbill.Digest([]any{op.ActorID, op.Action, op.RequestID, ref})
		if err := r.saveBill(ctx, bill, key, versions[ref], itemIDs); err != nil {
			return err
		}
		billIDs[ref] = bill.ID
		result.BillIDs = append(result.BillIDs, bill.ID)
	}
	paymentIDs := map[int]int{}
	for _, payment := range b.Payments {
		if payment.ID > 0 {
			continue
		}
		row := &models.Payment{
			TenantID:   op.TenantID,
			RoomID:     op.RoomID,
			ActorID:    op.ActorID,
			Kind:       payment.Kind,
			Amount:     payment.Amount,
			OccurredAt: payment.OccurredAt,
			Reason:     payment.Reason,
			Channel:    payment.Channel,
			OriginalID: payment.OriginalID,
		}
		if row.OriginalID < 0 {
			row.OriginalID = paymentIDs[row.OriginalID]
			if row.OriginalID == 0 {
				return rentbill.ErrPaymentSource
			}
		}
		if err := q.Payment.WithContext(ctx).Create(row); err != nil {
			return err
		}
		paymentIDs[payment.ID] = row.ID
		for _, a := range payment.Allocations {
			if a.ItemID < 0 {
				a.ItemID = itemIDs[[2]int{a.BillID, a.ItemID}]
				if a.ItemID == 0 {
					return rentbill.ErrPaymentSource
				}
			}
			if a.BillID < 0 {
				a.BillID = billIDs[a.BillID]
				if a.BillID == 0 {
					return rentbill.ErrPaymentSource
				}
			}
			if err := q.PaymentAllocation.WithContext(ctx).Create(&models.PaymentAllocation{
				PaymentID: row.ID, BillID: a.BillID, ItemID: a.ItemID, Amount: a.Amount,
			}); err != nil {
				return err
			}
		}
		result.PaymentIDs = append(result.PaymentIDs, row.ID)
	}
	return nil
}

func (r *BookRepository) saveBill(
	ctx context.Context,
	b *rentbill.RentBill,
	key string,
	version int,
	ids map[[2]int]int,
) error {
	row, err := toModelRentBill(b)
	if err != nil {
		return err
	}
	q := r.q
	billID := b.ID
	if b.ID < 0 {
		row.IssueKey = key
		if err := q.RentBill.WithContext(ctx).Create(row); err != nil {
			return err
		}
		b.ID = row.ID
	} else {
		m := q.RentBill
		res, err := m.WithContext(ctx).
			Where(m.ID.Eq(b.ID), m.TenantID.Eq(b.TenantID), m.Version.Eq(version), m.DeletedAt.IsNull()).
			Select(m.BaseRent, m.MeterFee, m.FixedFee, m.TotalAmount, m.Settled, m.Status, m.Version, m.PaidAt, m.DueDate, m.NotifiedDate, m.Remark, m.FollowUpDate, m.FollowUp, m.FollowUpsJSON).
			Updates(row)
		if err != nil {
			return err
		}
		if res.RowsAffected != 1 {
			return rentbill.ErrBillChanged
		}
	}
	for _, item := range b.Items {
		var active *string
		if b.Status != rentbill.StatusCancelled {
			active = &item.Original.Key
		}
		adjustments, err := json.Marshal(item.Adjustments)
		if err != nil {
			return err
		}
		record := &models.BillItem{
			TenantID:        b.TenantID,
			BillID:          b.ID,
			ActiveKey:       active,
			Kind:            item.Original.Kind,
			SourceKey:       item.Original.Key,
			Amount:          item.Amount,
			Settled:         item.Settled,
			Waived:          item.Waived,
			AdjustmentsJSON: string(adjustments),
		}
		m := q.BillItem
		if item.ID > 0 {
			if _, err := m.WithContext(ctx).
				Where(m.ID.Eq(item.ID), m.BillID.Eq(b.ID), m.TenantID.Eq(b.TenantID)).
				Select(m.Amount, m.Settled, m.Waived, m.ActiveKey, m.AdjustmentsJSON).
				Updates(record); err != nil {
				return err
			}
			continue
		}
		snapshot, err := json.Marshal(item.Original)
		if err != nil {
			return err
		}
		record.SnapshotJSON = string(snapshot)
		if err := m.WithContext(ctx).Create(record); err != nil {
			return err
		}
		ids[[2]int{billID, item.ID}] = record.ID
	}
	return nil
}

func (r *BookRepository) saveSettlement(
	ctx context.Context,
	b *rentbill.Book,
	result *rentbill.Result,
) error {
	v := b.Lease
	s := b.Settlements[len(b.Settlements)-1]
	s.BillIDs = result.BillIDs
	s.DepositBalance = b.DepositBalance()
	if s.Deferred {
		s.DepositBefore = s.DepositBalance
	}
	s.Outstanding, s.Credit = 0, 0
	for _, bill := range b.Bills {
		if bill.Status == rentbill.StatusCancelled {
			continue
		}
		s.Outstanding += bill.Balance()
		s.Credit += bill.Credit()
		for _, item := range bill.Items {
			line := item.Basis()
			s.Lines = append(s.Lines, rentbill.SettlementLine{
				BillID: bill.ID, Label: line.Label,
				Start: line.Start, End: line.End, Amount: item.Amount, Settled: item.Settled,
			})
		}
	}
	s.PaymentIDs = result.PaymentIDs
	snapshot, err := json.Marshal(s)
	if err != nil {
		return err
	}
	q := r.q
	row := &models.CheckoutSettlement{
		TenantID:     v.ID,
		ActorID:      s.ActorID,
		Version:      s.Version,
		SnapshotJSON: string(snapshot),
	}
	if err := q.CheckoutSettlement.WithContext(ctx).Create(row); err != nil {
		return err
	}
	t := q.Tenant
	update := t.WithContext(ctx).
		Where(t.ID.Eq(v.ID), t.RoomID.Eq(v.RoomID), t.Version.Eq(v.Version))
	if s.Version == 1 {
		update = update.Where(t.CheckoutDate.IsNull())
	}
	res, err := update.UpdateSimple(
		t.CheckoutDate.Value(s.Date),
		t.LastRentDate.Value(s.LastRentDate),
		t.Refund.Value(*v.Refund),
		t.CheckoutRemark.Value(s.Reason),
		t.Version.Value(v.Version+1),
	)
	if err != nil {
		return err
	}
	if res.RowsAffected != 1 {
		return tenant.ErrConflict
	}
	if s.Version == 1 {
		m := q.Room
		if _, err := m.WithContext(ctx).
			Where(m.ID.Eq(v.RoomID), m.UnitID.Eq(v.UnitID), m.DeletedAt.IsNull()).
			UpdateSimple(m.IsActive.Value(true)); err != nil {
			return err
		}
	}
	result.SettlementVersion = s.Version
	return nil
}
