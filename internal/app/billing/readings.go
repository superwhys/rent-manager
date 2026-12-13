package billing

import (
	"context"
	"sort"
	"strings"
	"time"

	appreading "github.com/superwhys/rent-manager/internal/app/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
)

type ReadingSlot struct {
	*meterreading.Slot
	RoomID      int    `json:"room_id"`
	RoomNo      string `json:"room_no"`
	UnitID      int    `json:"unit_id"`
	TenantID    int    `json:"tenant_id"`
	PeriodMonth string `json:"period_month"`
	Archived    bool   `json:"is_active"`
	RentDue     bool   `json:"rent_due"`
	Revision    string `json:"revision"`
	Pending     bool   `json:"pending_review"`
}

type Readings struct {
	UnitID    int                                   `json:"unit_id"`
	Month     string                                `json:"period_month"`
	Rooms     []ReadingSlot                         `json:"rooms"`
	Summaries []appreading.MeterItemSummaryResponse `json:"summaries"`
	Total     int                                   `json:"total_fee"`
	Missing   int                                   `json:"missing_count"`
}

func slots(b *rentbill.Book) ([]ReadingSlot, error) {
	v := b.Lease
	months, err := v.Calendar()
	if err != nil {
		return nil, err
	}
	list, err := meterreading.Schedule(v, months, b.Points)
	if err != nil {
		return nil, err
	}
	revision := b.Revision()
	rentDates := map[string]bool{}
	for _, m := range months {
		for _, line := range m.Charges {
			if line.Kind == "RENT" {
				rentDates[line.DueDate] = true
			}
		}
	}
	result := make([]ReadingSlot, 0, len(list))
	for _, slot := range list {
		result = append(
			result,
			ReadingSlot{
				Slot:        slot,
				RoomID:      v.RoomID,
				RoomNo:      v.RoomNo,
				UnitID:      v.UnitID,
				TenantID:    v.ID,
				PeriodMonth: slot.Date[:7],
				Archived:    v.CheckoutDate != nil,
				RentDue:     rentDates[slot.Date],
				Revision:    revision,
				Pending:     needsReview(b),
			},
		)
	}
	return result, nil
}

func (s *Service) Readings(ctx context.Context, req *ReadingQuery) (*Readings, error) {
	a, err := s.access(ctx, req.UnitID, rbac.PermissionMeterReadingView)
	if err != nil {
		return nil, err
	}
	from, to, err := dateRange(req.Month, req.From, req.To)
	if err != nil {
		return nil, err
	}
	if to == "" {
		to = s.today()
	}
	books, err := s.books.List(ctx, a.Scope)
	if err != nil {
		return nil, err
	}
	out := &Readings{
		UnitID:    req.UnitID,
		Month:     req.Month,
		Rooms:     []ReadingSlot{},
		Summaries: []appreading.MeterItemSummaryResponse{},
	}
	sums := map[int]*appreading.MeterItemSummaryResponse{}
	for _, b := range books {
		list, err := slots(b)
		if err != nil {
			return nil, err
		}
		for _, slot := range list {
			if !includes(slot.Date, from, to) ||
				slot.Archived && !req.IncludeVacant && slot.Missing == 0 {
				continue
			}
			out.Rooms = append(out.Rooms, slot)
			out.Total += slot.Total
			out.Missing += slot.Missing
			for _, l := range slot.Lines {
				item := l.Item
				if sums[item.ID] == nil {
					sums[item.ID] = &appreading.MeterItemSummaryResponse{
						MeterItemID: item.ID,
						Code:        item.Code,
						Unit:        item.Unit,
						CalcType:    item.CalcType,
						UnitPrice:   item.UnitPrice,
					}
				}
				sum := sums[item.ID]
				if l.Recorded {
					sum.Recorded++
				} else if !l.Covered {
					sum.Missing++
				}
				sum.Fee += l.Fee
				if l.Usage != nil {
					sum.UsageAmount += *l.Usage
				}
			}
		}
	}
	sort.SliceStable(out.Rooms, func(i, j int) bool {
		p, q := out.Rooms[i], out.Rooms[j]
		if p.Date != q.Date {
			return p.Date < q.Date
		}
		return p.RoomNo < q.RoomNo
	})
	for _, v := range sums {
		out.Summaries = append(out.Summaries, *v)
	}
	sort.Slice(
		out.Summaries,
		func(i, j int) bool { return out.Summaries[i].MeterItemID < out.Summaries[j].MeterItemID },
	)
	return out, nil
}

func (s *Service) Reading(ctx context.Context, req *RoomReadingQuery) (*ReadingSlot, error) {
	a, err := s.roomAccess(ctx, req.RoomID, rbac.PermissionMeterReadingView)
	if err != nil {
		return nil, err
	}
	b, err := s.book(ctx, a, req.TenantID)
	if err != nil {
		return nil, err
	}
	list, err := slots(b)
	if err != nil {
		return nil, err
	}
	for _, v := range list {
		if v.Date == req.Date && (req.Kind == "" || v.Kind == req.Kind) {
			return &v, nil
		}
	}
	return nil, meterreading.ErrNotFound
}

func makePoints(
	b *rentbill.Book,
	actor, date, kind string,
	inputs []ReadingInput,
	now time.Time,
) ([]meterreading.Point, error) {
	if len(inputs) == 0 {
		return nil, meterreading.ErrReadingsRequired
	}
	day, err := time.ParseInLocation(time.DateOnly, date, shanghai)
	v := b.Lease
	if err != nil || date < v.StartDate || v.CheckoutDate != nil && date > *v.CheckoutDate ||
		day.After(now) {
		return nil, meterreading.ErrPointDate
	}
	extra := kind == meterreading.Replacement || kind == meterreading.RateBoundary
	list, err := meterreading.Slots(v, b.Points)
	if err != nil {
		return nil, err
	}
	allowed := map[int]tenant.Fee{}
	if extra {
		for _, item := range v.TermAt(date).Items {
			if item.CalcType == meteritem.CalcTypeDifference {
				allowed[item.ID] = item
			}
		}
	} else {
		for _, slot := range list {
			if slot.Date == date && slot.Kind == kind {
				for _, l := range slot.Lines {
					allowed[l.Item.ID] = l.Item
				}
			}
		}
	}
	if len(allowed) == 0 {
		return nil, meterreading.ErrPointDate
	}
	points := make([]meterreading.Point, 0, len(inputs))
	active := meterreading.Latest(b.Points)
	seen := map[int]bool{}
	for _, input := range inputs {
		if seen[input.ItemID] {
			return nil, meterreading.ErrDuplicateMeterItem
		}
		seen[input.ItemID] = true
		if _, ok := allowed[input.ItemID]; !ok {
			for _, fee := range v.TermAt(date).Items {
				if fee.ID == input.ItemID && fee.CalcType == meteritem.CalcTypeFixed {
					return nil, meterreading.ErrFixedItemNoReading
				}
			}
			return nil, meterreading.ErrRoomMeterItemNotAssigned
		}
		if input.Value == nil || *input.Value < 0 {
			return nil, meterreading.ErrInvalidCurrentReading
		}
		if (kind == meterreading.Replacement) != (input.NewBaseline != nil) ||
			input.NewBaseline != nil && *input.NewBaseline < 0 {
			return nil, meterreading.ErrInvalidPreviousReading
		}
		at := day
		if input.At != nil {
			at = *input.At
		}
		actual := at.In(shanghai).Format(time.DateOnly)
		if at.After(now) || actual < v.StartDate ||
			v.CheckoutDate != nil && actual > *v.CheckoutDate ||
			kind != meterreading.Regular && actual != date {
			return nil, meterreading.ErrPointDate
		}
		p := meterreading.Point{
			Date:        date,
			Kind:        kind,
			At:          at.Truncate(time.Millisecond),
			ItemID:      input.ItemID,
			ReaderID:    actor,
			Value:       *input.Value,
			NewBaseline: input.NewBaseline,
			Remark:      strings.TrimSpace(input.Remark),
			Combined:    input.Combined,
		}
		previous := active[p.Key()]
		if previous.SharedPointID > 0 {
			return nil, meterreading.ErrSharedPoint
		}
		p.SharedPointID = previous.SharedPointID
		p.Version = previous.Version + 1
		if extra {
			for _, point := range active {
				if point.ItemID == p.ItemID && point.At.Equal(p.At) && point.Key() != p.Key() {
					return nil, meterreading.ErrPointDate
				}
			}
		}
		points = append(points, p)
	}
	return points, nil
}

func handoverDraft(
	next *rentbill.Book,
	points []meterreading.Point,
	a access,
) (*HandoverPreview, error) {
	if next == nil {
		return nil, nil
	}
	latest := meterreading.Latest(next.Points)
	var revised []meterreading.Point
	for _, end := range points {
		if end.Kind != meterreading.Closing {
			continue
		}
		key := meterreading.Point{
			Kind:   meterreading.Opening,
			Date:   end.Date,
			ItemID: end.ItemID,
		}.Key()
		start, exists := latest[key]
		if !exists || start.Value == end.Value {
			continue
		}
		if !a.owner() {
			return nil, meterreading.ErrSharedPoint
		}
		revised = append(revised, meterreading.Point{
			Kind:     meterreading.Opening,
			Date:     end.Date,
			At:       end.At,
			Value:    end.Value,
			ItemID:   end.ItemID,
			ReaderID: a.actor,
			Version:  start.Version + 1,
		})
	}
	if len(revised) == 0 {
		return nil, nil
	}
	before, err := next.Plan()
	if err != nil {
		return nil, err
	}
	if needsReview(next) || len(before.Changes) != 0 {
		return nil, rentbill.ErrReviewRequired
	}
	trial := *next
	trial.Points = append(append([]meterreading.Point(nil), next.Points...), revised...)
	plan, err := trial.Plan()
	if err != nil {
		return nil, err
	}
	return &HandoverPreview{
		TenantID: next.Lease.ID,
		Revision: next.Revision(),
		Openings: revised,
		Changes:  plan.Changes,
	}, nil
}

func (s *Service) readingDraft(
	b *rentbill.Book,
	a access,
	cmd *ReadingCommand,
) (*ReadingPreview, error) {
	if cmd.Revision != b.Revision() {
		return nil, rentbill.ErrBillChanged
	}
	var points []meterreading.Point
	var err error
	if cmd.ReviewID > 0 {
		if !a.owner() {
			return nil, rbac.ErrForbidden
		}
		for _, review := range b.Reviews {
			if review.ID == cmd.ReviewID {
				points = review.Points
			}
		}
		if len(points) == 0 {
			return nil, meterreading.ErrNotFound
		}
	} else {
		if needsReview(b) {
			return nil, meterreading.ErrReview
		}
		points, err = makePoints(b, a.actor, cmd.Date, cmd.Kind, cmd.Inputs, s.now())
		if err != nil {
			return nil, err
		}
	}
	trial := *b
	trial.Points = append(append([]meterreading.Point(nil), b.Points...), points...)
	plan, err := trial.Plan()
	if err != nil {
		return nil, err
	}
	preview := &ReadingPreview{Points: points, Extra: []rentbill.Snapshot{}}
	for _, change := range plan.Changes {
		if change.Before.Kind != "METER" {
			continue
		}
		preview.Review = true
		if a.owner() {
			preview.Changes = append(preview.Changes, change)
		}
	}
	if a.owner() {
		// Backfilling a gap covered by an issued bill needs both sides of the
		// correction in the same operation, without opening unrelated rent.
		for _, g := range plan.Groups {
			for _, line := range g.Lines {
				if line.Kind != "METER" {
					continue
				}
				for _, change := range plan.Changes {
					old := change.Before
					if old.Kind == "METER" && old.ItemID == line.ItemID &&
						line.Start >= old.Start &&
						line.End < old.End {
						preview.Extra = append(preview.Extra, line)
						break
					}
				}
			}
		}
	}
	preview.Handover, err = handoverDraft(b.Following, points, a)
	if err != nil {
		return nil, err
	}
	if preview.Handover != nil {
		preview.Review = true
		if preview.Changes == nil {
			preview.Changes = []rentbill.Change{}
		}
	}
	preview.Hash = rentbill.Digest([]any{cmd.Revision, preview})
	return preview, nil
}

func (s *Service) PreviewReading(
	ctx context.Context,
	cmd *ReadingCommand,
) (*ReadingPreview, error) {
	a, err := s.roomAccess(
		ctx,
		cmd.RoomID,
		rbac.PermissionMeterReadingView,
		rbac.PermissionMeterReadingManage,
	)
	if err != nil {
		return nil, err
	}
	a.WithHandover = cmd.Kind == meterreading.Closing || cmd.ReviewID > 0
	b, err := s.book(ctx, a, cmd.TenantID)
	if err != nil {
		return nil, err
	}
	preview, err := s.readingDraft(b, a, cmd)
	if err != nil || !a.owner() || !preview.Review {
		return preview, err
	}
	// Simulate the optional transfer on the request-local book. No writes here.
	preview.Transferable, err = b.ApplyReadingChanges(
		preview.Changes,
		preview.Extra,
		true,
		a.actor,
		s.now(),
	)
	return preview, err
}

func (s *Service) SaveReadings(ctx context.Context, cmd *ReadingCommand) (rentbill.Result, error) {
	a, err := s.roomAccess(
		ctx,
		cmd.RoomID,
		rbac.PermissionMeterReadingView,
		rbac.PermissionMeterReadingManage,
	)
	if err != nil {
		return rentbill.Result{}, err
	}
	a.TenantID = cmd.TenantID
	a.WithHandover = cmd.Kind == meterreading.Closing || cmd.ReviewID > 0
	return s.change(
		ctx,
		a,
		"read",
		cmd.RequestID,
		[]any{cmd.RoomID, cmd},
		func(b *rentbill.Book) error {
			now := s.now()
			if cmd.Reject && a.owner() && cmd.ReviewID > 0 && cmd.Revision == b.Revision() {
				for _, r := range b.Reviews {
					if r.ID == cmd.ReviewID {
						r.ResolvedAt = &now
						return nil
					}
				}
				return meterreading.ErrNotFound
			}
			preview, err := s.readingDraft(b, a, cmd)
			if err != nil {
				return err
			}
			if preview.Hash == "" || preview.Hash != cmd.PreviewHash {
				return rentbill.ErrBillChanged
			}
			if next := preview.Handover; next != nil {
				if !a.owner() || !cmd.ConfirmHandover || cmd.DeferReview || cmd.TransferCredit {
					return meterreading.ErrSharedPoint
				}
				b.Following.AddPoints(next.Openings)
				if err := b.Following.ApplyChanges(
					next.Changes,
					a.actor,
					"更正上户交接读数",
					now,
				); err != nil {
					return err
				}
			}
			if cmd.DeferReview && (!preview.Review || cmd.ReviewID > 0 || cmd.TransferCredit) {
				return meterreading.ErrReview
			}
			if preview.Review && (!a.owner() || cmd.DeferReview) {
				b.Reviews = append(
					b.Reviews,
					&rentbill.MeterReview{ActorID: a.actor, Points: preview.Points},
				)
				return nil
			}
			if preview.Review && !cmd.ConfirmChanges {
				return meterreading.ErrReview
			}
			b.AddPoints(preview.Points)
			for _, r := range b.Reviews {
				if r.ID == cmd.ReviewID {
					r.ResolvedAt = &now
				}
			}
			_, err = b.ApplyReadingChanges(
				preview.Changes,
				preview.Extra,
				cmd.TransferCredit,
				a.actor,
				now,
			)
			return err
		},
	)
}
