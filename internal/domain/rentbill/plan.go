package rentbill

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/xerr"
)

var (
	ErrReviewRequired    = xerr.New(206018, "费用依据已变更，请由房东确认差额")
	ErrAlreadyCovered    = xerr.New(206019, "本次没有待生成的费用，请刷新账单")
	ErrInvalidAdjustment = xerr.New(206020, "请核对调整原因、来源及金额，不能减为负数")
	ErrSettled           = xerr.New(206021, "账单有结算记录，请调整费用或更正收款")
	ErrInvalidDueDate    = xerr.New(206022, "请核对计划日期、通知日期与付款截止日")
	ErrOperation         = xerr.New(206023, "请求号缺失或已用于其他操作，请刷新重试")
)

type MeterReview struct {
	ID         int                  `json:"id"`
	ActorID    string               `json:"actor_id"`
	Points     []meterreading.Point `json:"points"`
	ResolvedAt *time.Time           `json:"-"`
}
type Book struct {
	// Following is loaded only to correct a shared, same-day handover.
	Following   *Book
	Reviews     []*MeterReview
	Settlements []Settlement
	Payments    []*Payment
	Lease       *tenant.Tenant
	Points      []meterreading.Point
	Bills       []*RentBill
}

// Snapshot is the original calculation. Corrections never replace it.
type Snapshot struct {
	tenant.Charge
	Reading *meterreading.Line `json:"reading,omitempty"`
}

type Adjustment struct {
	At      time.Time `json:"at"`
	ActorID string    `json:"actor_id"`
	Reason  string    `json:"reason"`
	Delta   int       `json:"delta"`
	Basis   *Snapshot `json:"basis,omitempty"`
}

type BillItem struct {
	ID          int          `json:"id"`
	Original    Snapshot     `json:"original"`
	Adjustments []Adjustment `json:"adjustments"`
	Amount      int          `json:"amount"`
	Settled     int          `json:"settled"`
	Waived      bool         `json:"waived"`
}

func (i *BillItem) Basis() Snapshot {
	for n := len(i.Adjustments) - 1; n >= 0; n-- {
		if i.Adjustments[n].Basis != nil {
			return *i.Adjustments[n].Basis
		}
	}
	return i.Original
}

type Group struct {
	Date         string     `json:"scheduled_date"`
	Lines        []Snapshot `json:"lines"`
	Amount       int        `json:"amount"`
	Missing      int        `json:"missing"`
	MissingItems []string   `json:"missing_items,omitempty"`
}

// SelectFee restricts only this issuance. Every unselected line remains
// outstanding in the next plan, even if the same date already has a bill.
func (g *Group) SelectFee(kind string) *Group {
	if g == nil || kind == "" {
		return g
	}
	out := &Group{Date: g.Date, Lines: []Snapshot{}}
	if kind == "METER" {
		out.Missing = g.Missing
		out.MissingItems = g.MissingItems
	}
	for _, line := range g.Lines {
		if line.Kind == kind {
			out.Lines = append(out.Lines, line)
			out.Amount += line.Amount
		}
	}
	if len(out.Lines) == 0 && out.Missing == 0 {
		return nil
	}
	return out
}

func (g *Group) Covers(bill *RentBill) bool {
	for _, item := range bill.Items {
		for _, line := range g.Lines {
			if line.Key == item.Original.Key {
				return true
			}
		}
	}
	return false
}

type Change struct {
	BillID int      `json:"bill_id"`
	ItemID int      `json:"item_id"`
	Before Snapshot `json:"before"`
	After  Snapshot `json:"after"`
	Delta  int      `json:"delta"`
}

type Plan struct {
	Groups  []*Group             `json:"groups"`
	Changes []Change             `json:"changes"`
	Slots   []*meterreading.Slot `json:"-"`
}

func (p *Plan) Group(date string) *Group {
	for _, g := range p.Groups {
		if g.Date == date {
			return g
		}
	}
	return nil
}

// Plan reconciles every expected charge with its lease-scoped source. An existing
// utility bill must not hide unbilled rent or vice versa.
func (b *Book) Plan() (*Plan, error) {
	return b.plan(nil)
}

func (b *Book) plan(replacing *RentBill) (*Plan, error) {
	months, err := b.Lease.Calendar()
	if err != nil {
		return nil, err
	}
	slots, err := meterreading.Schedule(b.Lease, months, b.Points)
	if err != nil {
		return nil, err
	}
	p := &Plan{Slots: slots, Groups: []*Group{}, Changes: []Change{}}
	planned := map[string]Snapshot{}
	var order []string
	add := func(row Snapshot) {
		planned[row.Key] = row
		order = append(order, row.Key)
	}
	dates := map[string]*Group{}
	group := func(date string) *Group {
		if dates[date] == nil {
			dates[date] = &Group{Date: date, Lines: []Snapshot{}}
			p.Groups = append(p.Groups, dates[date])
		}
		return dates[date]
	}
	for _, m := range months {
		for _, line := range m.Charges {
			add(Snapshot{Charge: line})
		}
	}
	for _, slot := range slots {
		for _, line := range slot.Lines {
			if line.Covered {
				continue
			}
			if !line.Recorded {
				g := group(slot.Date)
				g.Missing++
				g.MissingItems = append(g.MissingItems, line.Item.Code)
				continue
			}
			if slot.Kind == meterreading.Opening || slot.Kind == meterreading.RateBoundary {
				continue
			}
			start := line.PreviousDate
			if start == "" {
				start = b.Lease.StartDate
				for _, m := range months {
					if m.Start < slot.Date {
						start = m.Start
					}
				}
			}
			end := slot.Date
			if line.Item.CalcType == meteritem.CalcTypeDifference && line.At != nil {
				end = line.At.In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format(time.DateOnly)
			}
			add(
				Snapshot{
					Charge: tenant.Charge{
						Key:     fmt.Sprintf("meter/%d/%s", line.Item.ID, slot.Date),
						Kind:    "METER",
						Label:   line.Item.Code,
						ItemID:  line.Item.ID,
						Start:   start,
						End:     end,
						DueDate: slot.Date,
						Amount:  line.Fee,
					},
					Reading: line,
				},
			)
		}
	}
	for _, bill := range b.Bills {
		if bill == replacing || bill.Status == StatusCancelled {
			continue
		}
		for _, item := range bill.Items {
			before := item.Basis()
			after, found := planned[before.Key]
			delete(planned, before.Key)
			if item.Waived {
				continue
			}
			if !found {
				// An earlier handover removes future charges. An already posted reading
				// cannot disappear on an ordinary write.
				// A removed charge already settled at zero is final. Its former
				// display breakdown cannot create a new adjustment by itself.
				if before.Amount == 0 {
					continue
				}
				if b.Lease.CheckoutDate == nil && before.Kind != "FIXED" {
					return nil, ErrReviewRequired
				}
				after = before
				after.Amount = 0
				after.Rates = nil
			}
			if different(before, after) {
				delta := max(-item.Amount, after.Amount-before.Amount)
				p.Changes = append(
					p.Changes,
					Change{
						BillID: bill.ID,
						ItemID: item.ID,
						Before: before,
						After:  after,
						Delta:  delta,
					},
				)
			}
		}
	}
	for _, key := range order {
		line, ok := planned[key]
		if !ok {
			continue
		}
		g := group(line.DueDate)
		if line.Amount > meteritem.MaxFixedAmount-g.Amount {
			return nil, ErrInvalidTotalAmount
		}
		g.Amount += line.Amount
		g.Lines = append(g.Lines, line)
	}
	sort.Slice(p.Groups, func(i, j int) bool { return p.Groups[i].Date < p.Groups[j].Date })
	return p, nil
}

// HasTransactions includes receipts that have already been reversed.
func (b *Book) HasTransactions(bill *RentBill) bool {
	if bill.Settled != 0 {
		return true
	}
	for _, p := range b.Payments {
		for _, part := range p.Allocations {
			if part.BillID == bill.ID {
				return true
			}
		}
	}
	return false
}

// Replacement only recalculates the original lines. Other charges due on
// the same day may have been deliberately left for a separate invoice.
func (b *Book) Replacement(bill *RentBill) (*Group, error) {
	plan, err := b.plan(bill)
	if err != nil {
		return nil, err
	}
	g := plan.Group(bill.ScheduledDate)
	if g == nil || len(bill.Items) == 0 {
		return nil, nil
	}
	keys := make(map[string]bool, len(bill.Items))
	for _, item := range bill.Items {
		keys[item.Original.Key] = true
	}
	result := &Group{Date: g.Date}
	for _, line := range g.Lines {
		if keys[line.Key] {
			result.Lines = append(result.Lines, line)
			result.Amount += line.Amount
		}
	}
	if len(result.Lines) != len(bill.Items) {
		return nil, nil
	}
	return result, nil
}

func different(a, b Snapshot) bool {
	if a.Amount != b.Amount || a.Start != b.Start || a.End != b.End || a.Label != b.Label {
		return true
	}
	if !slices.Equal(a.Rates, b.Rates) {
		return true
	}
	x, y := a.Reading, b.Reading
	if x == nil || y == nil {
		return x != y
	}
	if x.Item != y.Item || x.Version != y.Version || x.Fee != y.Fee ||
		len(x.Segments) != len(y.Segments) {
		return true
	}
	if x.Usage == nil || y.Usage == nil {
		return x.Usage != y.Usage
	}
	for i, seg := range x.Segments {
		next := y.Segments[i]
		if seg.Current != next.Current || seg.Previous != next.Previous ||
			seg.UnitPrice != next.UnitPrice ||
			!seg.From.Equal(next.From) ||
			!seg.To.Equal(next.To) {
			return true
		}
	}
	return *x.Usage != *y.Usage
}

func (b *Book) Bill(id int) *RentBill {
	for _, bill := range b.Bills {
		if bill.ID == id {
			return bill
		}
	}
	return nil
}

func (b *RentBill) Item(id int) *BillItem {
	for _, line := range b.Items {
		if line.ID == id {
			return line
		}
	}
	return nil
}

func (b *RentBill) Balance() int {
	if b.Status == StatusCancelled {
		return 0
	}
	return max(0, b.TotalAmount-b.Settled)
}

func (b *RentBill) Credit() int {
	if b.Status == StatusCancelled {
		return 0
	}
	return max(0, b.Settled-b.TotalAmount)
}

func (b *RentBill) DaysOverdue(day string) int {
	if b.Balance() == 0 || b.NotifiedDate == "" || b.DueDate == "" || day <= b.DueDate {
		return 0
	}
	due, _ := time.Parse(time.DateOnly, b.DueDate)
	at, _ := time.Parse(time.DateOnly, day)
	return int(at.Sub(due).Hours() / 24)
}

// Refresh derives current balances from lines. Posted snapshots are unchanged.
func (b *RentBill) Refresh(now time.Time) error {
	b.TotalAmount, b.Settled, b.BaseRent, b.FixedFee, b.MeterFee = 0, 0, 0, 0, 0
	for _, item := range b.Items {
		if item.Amount < 0 || item.Settled < 0 ||
			item.Amount > meteritem.MaxFixedAmount-b.TotalAmount ||
			item.Settled > meteritem.MaxFixedAmount-b.Settled {
			return ErrInvalidTotalAmount
		}
		b.TotalAmount += item.Amount
		b.Settled += item.Settled
		switch item.Original.Kind {
		case "RENT":
			b.BaseRent += item.Amount
		case "FIXED":
			b.FixedFee += item.Amount
		case "METER":
			b.MeterFee += item.Amount
		default:
			return ErrInvalidAdjustment
		}
	}
	b.Version++
	if b.Status == StatusCancelled {
		return nil
	}
	if b.Balance() > 0 {
		b.Status = StatusUnpaid
		b.PaidAt = nil
	} else {
		b.Status = StatusPaid
		if b.PaidAt == nil && b.Settled > 0 {
			b.PaidAt = &now
		}
	}
	return nil
}

// IssueFirstBill only charges what falls due at check-in. Missing opening
// readings stay on the reading schedule and never create a utility charge.
func (b *Book) IssueFirstBill(op tenant.SaveOptions, now time.Time) error {
	plan, err := b.Plan()
	if err != nil {
		return err
	}
	bill, err := b.Issue(plan.Group(b.Lease.StartDate), "", now)
	if err != nil {
		return err
	}
	if bill.TotalAmount != op.FirstTotal-b.Lease.Deposit {
		return ErrBillChanged
	}
	if !op.CollectOnCheckIn || op.FirstTotal == 0 {
		return nil
	}
	p := &Payment{ActorID: op.ActorID, Amount: op.FirstTotal, OccurredAt: now, Reason: op.PaymentRemark}
	if bill.TotalAmount > 0 {
		p.Allocations = append(p.Allocations, Allocation{BillID: bill.ID, Amount: bill.TotalAmount})
	}
	if b.Lease.Deposit > 0 {
		p.Allocations = append(p.Allocations, Allocation{Amount: b.Lease.Deposit})
	}
	return b.Receive(p, now)
}

func (b *Book) Issue(g *Group, remark string, now time.Time) (*RentBill, error) {
	if g == nil || len(g.Lines) == 0 {
		return nil, ErrAlreadyCovered
	}
	bill := &RentBill{
		PaymentMonths: b.Lease.PaymentMonthsAt(g.Date),
		ID:            -1 - len(b.Bills),
		TenantID:      b.Lease.ID,
		RoomID:        b.Lease.RoomID,
		RoomNo:        b.Lease.RoomNo,
		PeriodMonth:   g.Date[:7],
		ScheduledDate: g.Date,
		DueDate:       g.Date,
		CreatedAt:     now,
		Status:        StatusUnpaid,
		Remark:        normalizeRemark(&remark),
		FixedItems:    []FixedItemSnapshot{},
		MeterReadings: []MeterReadingSnapshot{},
	}
	for i, line := range g.Lines {
		bill.Items = append(
			bill.Items,
			&BillItem{ID: -1 - i, Original: line, Amount: line.Amount, Adjustments: []Adjustment{}},
		)
		switch line.Kind {
		case "FIXED":
			bill.FixedItems = append(
				bill.FixedItems,
				FixedItemSnapshot{MeterItemID: line.ItemID, Code: line.Label, Amount: line.Amount},
			)
		case "METER":
			l := line.Reading
			item := l.Item
			frozen := &meteritem.MeterItem{
				ID:        item.ID,
				Unit:      item.Unit,
				Code:      item.Code,
				UnitPrice: item.UnitPrice,
				CalcType:  item.CalcType,
			}
			bill.MeterReadings = append(
				bill.MeterReadings,
				MeterReadingSnapshot{
					ID:              l.PointID,
					RoomID:          bill.RoomID,
					PeriodMonth:     bill.PeriodMonth,
					MeterItem:       frozen,
					PreviousReading: l.Previous,
					CurrentReading:  *l.Current,
					UsageAmount:     l.Usage,
					ReadingTime:     *l.At,
					ReaderID:        &l.ReaderID,
					Source:          meterreading.SourceManual,
					Remark:          &l.Remark,
					Fee:             l.Fee,
					IsRecorded:      true,
				},
			)
		}
	}
	if err := bill.Refresh(now); err != nil {
		return nil, err
	}
	b.Bills = append(b.Bills, bill)
	return bill, nil
}

func (b *Book) ApplyChanges(changes []Change, actor, reason string, now time.Time) error {
	touched := make(map[int]bool)
	for _, change := range changes {
		bill := b.Bill(change.BillID)
		if bill == nil || bill.Status == StatusCancelled {
			return ErrBillChanged
		}
		item := bill.Item(change.ItemID)
		if item == nil || item.Waived || change.Delta < -item.Amount {
			return ErrBillChanged
		}
		item.Adjustments = append(
			item.Adjustments,
			Adjustment{
				At:      now,
				ActorID: actor,
				Reason:  reason,
				Delta:   change.Delta,
				Basis:   &change.After,
			},
		)
		item.Amount += change.Delta
		touched[bill.ID] = true
	}
	for _, bill := range b.Bills {
		if !touched[bill.ID] {
			continue
		}
		if err := bill.Refresh(now); err != nil {
			return err
		}
		if bill.Credit() > 0 {
			if err := b.restoreCredit(bill, actor, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// ApplyReadingChanges posts both sides of a correction. Only the same meter's
// newly increased charges may receive this optional transfer, never old debt.
func (b *Book) ApplyReadingChanges(
	changes []Change,
	extra []Snapshot,
	transfer bool,
	actor string,
	now time.Time,
) (int, error) {
	if err := b.ApplyChanges(changes, actor, "更正读数", now); err != nil {
		return 0, err
	}
	type target struct {
		bill  *RentBill
		line  *BillItem
		limit int
	}
	var targets []target
	for _, c := range changes {
		if c.Delta > 0 {
			bill := b.Bill(c.BillID)
			targets = append(targets, target{bill, bill.Item(c.ItemID), c.Delta})
		}
	}
	for len(extra) > 0 {
		g := &Group{Date: extra[0].DueDate}
		for len(extra) > 0 && extra[0].DueDate == g.Date {
			g.Lines = append(g.Lines, extra[0])
			extra = extra[1:]
		}
		bill, err := b.Issue(g, "补抄差额", now)
		if err != nil {
			return 0, err
		}
		for _, line := range bill.Items {
			targets = append(targets, target{bill, line, line.Amount})
		}
	}
	if !transfer {
		return 0, nil
	}
	total := 0
	for _, c := range changes {
		if c.Delta >= 0 || c.Before.Kind != "METER" {
			continue
		}
		from := b.Bill(c.BillID)
		left := min(from.Credit(), -c.Delta)
		for i := range targets {
			t := &targets[i]
			if t.line.Original.ItemID != c.Before.ItemID || t.bill == from {
				continue
			}
			n := min(left, t.limit, t.bill.Balance(), t.line.Amount-t.line.Settled)
			if n <= 0 {
				continue
			}
			if err := b.transferTo(from.ID, t.bill.ID, t.line.ID, n, actor, now); err != nil {
				return 0, err
			}
			t.limit -= n
			total += n
			left -= n
		}
	}
	return total, nil
}
