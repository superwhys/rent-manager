package mysql

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

func (r *TenantRepository) Previous(
	ctx context.Context,
	owner string,
	v *tenant.Tenant,
) ([]tenant.Handover, error) {
	var ids []int
	for _, fee := range v.TermAt(v.StartDate).Items {
		if fee.CalcType == meteritem.CalcTypeDifference {
			ids = append(ids, fee.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	t := r.q.Tenant
	q := r.scoped(ctx, owner, v.UnitID).
		Where(t.RoomID.Eq(v.RoomID), t.CheckoutDate.Lte(v.StartDate))
	if v.ID > 0 {
		q = q.Where(t.ID.Lt(v.ID))
	}
	prior, err := q.Order(t.CheckoutDate.Desc(), t.ID.Desc()).Take()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m := r.q.MeterReading
	rows, err := m.WithContext(ctx).Where(
		m.RoomID.Eq(v.RoomID), m.TenantID.Eq(prior.ID), m.DeletedAt.IsNull(),
		m.ScheduledDate.Eq(*prior.CheckoutDate),
		m.Kind.In(meterreading.Regular, meterreading.Closing),
		m.MeterItemID.In(ids...),
	).
		Order(m.MeterItemID.Asc(), m.Version.Desc(), m.ID.Desc()).Find()
	if err != nil {
		return nil, err
	}
	var out []tenant.Handover
	for _, row := range rows {
		if len(out) > 0 && out[len(out)-1].ItemID == row.MeterItemID {
			continue
		}
		out = append(
			out,
			tenant.Handover{
				ID:       row.ID,
				TenantID: row.TenantID,
				Date:     row.ScheduledDate,
				ItemID:   row.MeterItemID,
				Value:    row.CurrentReading,
				At:       row.ReadingTime,
			},
		)
	}
	return out, nil
}

func saveOpenings(
	ctx context.Context,
	q *query.Query,
	id int,
	v *tenant.Tenant,
	actor string,
	prior []tenant.Handover,
) error {
	date, err := time.ParseInLocation(
		time.DateOnly,
		v.StartDate,
		time.FixedZone("Asia/Shanghai", 8*60*60),
	)
	if err != nil {
		return tenant.ErrDates
	}
	values := map[int]float64{}
	for _, row := range prior {
		if row.Date == v.StartDate {
			values[row.ItemID] = row.Value
		}
	}
	for _, row := range v.Openings {
		values[row.MeterItemID] = *row.Reading
	}
	for _, fee := range v.TermAt(v.StartDate).Items {
		value, ok := values[fee.ID]
		if !ok {
			continue
		}
		p := meterreading.Point{
			ItemID:   fee.ID,
			Date:     v.StartDate,
			Kind:     meterreading.Opening,
			At:       date,
			Version:  1,
			ReaderID: actor,
			Value:    value,
		}
		if err := meterreading.ConnectOpening(&p, prior); err != nil {
			return err
		}
		if err := q.MeterReading.WithContext(ctx).Create(pointRecord(v.RoomID, id, p)); err != nil {
			return err
		}
	}
	return nil
}

func pointRecord(roomID, tenantID int, p meterreading.Point) *models.MeterReading {
	return &models.MeterReading{
		RoomID:         roomID,
		TenantID:       tenantID,
		MeterItemID:    p.ItemID,
		Kind:           p.Kind,
		ScheduledDate:  p.Date,
		PeriodMonth:    p.Date[:7],
		PointKey:       fmt.Sprintf("%d/%s", tenantID, p.Key()),
		Version:        p.Version,
		ReadingTime:    p.At,
		ReaderID:       &p.ReaderID,
		Source:         meterreading.SourceManual,
		Remark:         &p.Remark,
		CurrentReading: p.Value,
		Combined:       p.Combined,
		NewBaseline:    p.NewBaseline,
		SharedPointID:  p.SharedPointID,
		UsageAmount:    p.Vacancy,
	}
}

// Late closing readings also have to respect a handover entered by the next
// occupant. Room locking serializes both leases, even after the first is archived.
func (r *BookRepository) linkFollowingOpening(
	ctx context.Context,
	owner string,
	v *tenant.Tenant,
	row *models.MeterReading,
) error {
	q := r.q
	t := q.Tenant
	next, err := (&TenantRepository{q: q}).scoped(ctx, owner, v.UnitID).
		Where(t.RoomID.Eq(v.RoomID), t.ID.Gt(v.ID), t.StartDate.Gte(row.ScheduledDate)).
		Order(t.StartDate.Asc(), t.ID.Asc()).Take()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	lease, err := toDomainTenant(next)
	if err != nil {
		return err
	}
	assigned := false
	for _, fee := range lease.TermAt(next.StartDate).Items {
		if fee.ID == row.MeterItemID && fee.CalcType == meteritem.CalcTypeDifference {
			assigned = true
			break
		}
	}
	if !assigned {
		return nil
	}
	m := q.MeterReading
	opening, err := m.WithContext(ctx).Where(m.TenantID.Eq(next.ID), m.RoomID.Eq(v.RoomID),
		m.ScheduledDate.Eq(next.StartDate),
		m.MeterItemID.Eq(row.MeterItemID), m.Kind.Eq(meterreading.Opening), m.DeletedAt.IsNull()).
		Order(m.Version.Desc()).Take()
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if opening == nil && next.StartDate != row.ScheduledDate {
		return nil
	}
	p := meterreading.Point{
		ItemID:   row.MeterItemID,
		Date:     next.StartDate,
		Kind:     meterreading.Opening,
		At:       row.ReadingTime,
		ReaderID: *row.ReaderID,
		Value:    row.CurrentReading,
	}
	if opening != nil {
		p = toPoint(opening)
		if p.SharedPointID != 0 && p.Value == row.CurrentReading {
			return nil
		}
	}
	previous := []tenant.Handover{
		{
			ID:     row.ID,
			Date:   row.ScheduledDate,
			ItemID: row.MeterItemID,
			Value:  row.CurrentReading,
			At:     row.ReadingTime,
		},
	}
	if err := meterreading.ConnectOpening(&p, previous); err != nil {
		return err
	}
	p.Version++
	return m.WithContext(ctx).Create(pointRecord(v.RoomID, next.ID, p))
}

// A jointly approved correction persists the next book separately, still under
// this room lock. All other one-sided writes retain the shared reading guard.
func pairedOpening(next *rentbill.Book, meterID int) bool {
	if next == nil {
		return false
	}
	for _, p := range next.Points {
		if p.ID == 0 && p.ItemID == meterID && p.Kind == meterreading.Opening {
			return true
		}
	}
	return false
}
