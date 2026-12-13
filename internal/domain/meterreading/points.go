package meterreading

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/xerr"
)

const (
	Opening      = "OPEN"
	Regular      = "MONTHLY"
	Closing      = "CLOSE"
	Replacement  = "REPLACE"
	RateBoundary = "RATE"
)

var (
	ErrSharedPoint     = xerr.New(205029, "同日交接的表底须一致，更正时请房东同时核对前后两份租约")
	ErrConfirmGap      = xerr.New(205025, "存在漏抄月份，请先补录或明确确认合并用量")
	ErrUnclearBoundary = xerr.New(205026, "缺少交接或换价读数，不能跨租约、换表或换价推算用量")
	ErrPointDate       = xerr.New(205027, "请核对实际抄表时间与该租约的计划日期")
	ErrReview          = xerr.New(205028, "更正会影响已出账的费用，请由房东核对差额")
)

// Point is append-only. Date is the scheduled day, At is the actual reading time.
type Point struct {
	ID            int       `json:"id"`
	ItemID        int       `json:"meter_item_id"`
	Version       int       `json:"version"`
	Date          string    `json:"scheduled_date"`
	Kind          string    `json:"kind"`
	Value         float64   `json:"current_reading"`
	At            time.Time `json:"reading_time"`
	NewBaseline   *float64  `json:"new_baseline,omitempty"`
	Combined      bool      `json:"combine_gap,omitempty"`
	SharedPointID int       `json:"shared_point_id,omitempty"`
	Vacancy       *float64  `json:"vacant_usage,omitempty"`
	ReaderID      string    `json:"reader_id,omitempty"`
	Remark        string    `json:"remark,omitempty"`
}

func (p Point) Key() string {
	if p.Kind == Replacement {
		return fmt.Sprintf("%d/%s/%d", p.ItemID, p.Kind, p.At.UnixMilli())
	}
	kind := p.Kind
	if kind == Closing {
		kind = Regular
	}
	return fmt.Sprintf("%d/%s/%s", p.ItemID, kind, p.Date)
}

type Segment struct {
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	Previous  float64   `json:"previous_reading"`
	Current   float64   `json:"current_reading"`
	Usage     float64   `json:"usage_amount"`
	UnitPrice float64   `json:"unit_price"`
	Amount    int       `json:"amount"`
}

type Line struct {
	Combined      bool       `json:"combine_gap,omitempty"`
	Item          tenant.Fee `json:"meter_item"`
	Previous      *float64   `json:"previous_reading,omitempty"`
	PreviousDate  string     `json:"previous_date,omitempty"`
	Current       *float64   `json:"current_reading,omitempty"`
	Usage         *float64   `json:"usage_amount,omitempty"`
	At            *time.Time `json:"reading_time,omitempty"`
	Fee           int        `json:"fee"`
	Covered       bool       `json:"covered"`
	Recorded      bool       `json:"is_recorded"`
	Gap           bool       `json:"gap"`
	Remark        string     `json:"remark,omitempty"`
	Version       int        `json:"version"`
	PointID       int        `json:"id,omitempty"`
	SharedPointID int        `json:"shared_point_id,omitempty"`
	Vacancy       *float64   `json:"vacant_usage,omitempty"`
	Segments      []Segment  `json:"segments,omitempty"`
	ReaderID      string     `json:"reader_id,omitempty"`
}

type Slot struct {
	Date    string  `json:"scheduled_date"`
	Kind    string  `json:"kind"`
	Lines   []*Line `json:"readings"`
	Total   int     `json:"total_fee"`
	Missing int     `json:"missing_count"`
}

func (s *Slot) Line(itemID int) *Line {
	for _, line := range s.Lines {
		if line.Item.ID == itemID {
			return line
		}
	}
	return nil
}

func Latest(points []Point) map[string]Point {
	latest := make(map[string]Point, len(points))
	for _, p := range points {
		if prev, ok := latest[p.Key()]; !ok || prev.Version < p.Version {
			latest[p.Key()] = p
		}
	}
	return latest
}

func Slots(v *tenant.Tenant, points []Point) ([]*Slot, error) {
	months, err := v.Calendar()
	if err != nil {
		return nil, err
	}
	return Schedule(v, months, points)
}

func Schedule(v *tenant.Tenant, months []tenant.Month, points []Point) ([]*Slot, error) {
	latest := Latest(points)
	slots := scheduledSlots(v, months, latest)
	extra := map[int][]Point{}
	for _, p := range latest {
		if p.Kind == Replacement || p.Kind == RateBoundary {
			extra[p.ItemID] = append(extra[p.ItemID], p)
		}
	}
	for id, ps := range extra {
		sort.Slice(extra[id], func(i, j int) bool { return ps[i].At.Before(ps[j].At) })
	}
	previous := map[int]Point{}
	directStart := map[int]string{}
	gaps := map[int][]*Line{}
	for _, slot := range slots {
		for _, line := range slot.Lines {
			item := line.Item
			id := item.ID
			key := Point{ItemID: id, Date: slot.Date, Kind: slot.Kind}.Key()
			p, exists := latest[key]
			if slot.Kind == Opening {
				delete(previous, id)
				delete(gaps, id)
			}
			last, hasLast := previous[id]
			if hasLast {
				line.Previous = &last.Value
				line.PreviousDate = readingDay(last)
			}
			if item.CalcType == meteritem.CalcTypeDirect {
				line.PreviousDate = directStart[id]
				if line.PreviousDate == "" {
					line.PreviousDate = directBegin(v, id, slot.Date)
				}
				directStart[id] = slot.Date
			}
			line.Gap = len(gaps[id]) > 0
			if !exists {
				if slot.Kind != Opening && slot.Kind != RateBoundary &&
					item.CalcType == meteritem.CalcTypeDifference {
					gaps[id] = append(gaps[id], line)
				}
				continue
			}
			if p.Value < 0 || math.IsNaN(p.Value) || math.IsInf(p.Value, 0) {
				return nil, ErrInvalidCurrentReading
			}
			line.PointID, line.Version, line.Recorded = p.ID, p.Version, true
			line.SharedPointID, line.Vacancy = p.SharedPointID, p.Vacancy
			line.Combined = p.Combined
			if slot.Kind == RateBoundary {
				continue
			}
			line.Current, line.At, line.Remark, line.ReaderID = &p.Value, &p.At, p.Remark, p.ReaderID
			if slot.Kind == Opening {
				previous[id] = p
				continue
			}
			if item.CalcType == meteritem.CalcTypeDirect {
				line.Usage = &p.Value
				fee, err := (&MeterReading{UsageAmount: line.Usage}).CalculateFee(item.UnitPrice)
				if err != nil {
					return nil, err
				}
				line.Fee = fee
			} else {
				if !hasLast {
					return nil, ErrUnclearBoundary
				}
				if p.At.Before(last.At) {
					return nil, ErrPointDate
				}
				if line.Gap {
					if !p.Combined {
						return nil, ErrConfirmGap
					}
					for _, skipped := range gaps[id] {
						skipped.Covered = true
					}
					delete(gaps, id)
				}
				if err := buildSegments(v, line, last, p, extra[id]); err != nil {
					return nil, err
				}
				previous[id] = p
			}
			if line.Fee > meteritem.MaxFixedAmount-slot.Total {
				return nil, ErrFeeOverflow
			}
			slot.Total += line.Fee
		}
	}
	if err := validatePoints(latest, slots); err != nil {
		return nil, err
	}
	for _, slot := range slots {
		for _, l := range slot.Lines {
			if !l.Recorded && !l.Covered {
				slot.Missing++
			}
		}
	}
	return slots, nil
}

func feeAt(v *tenant.Tenant, id int, day string) (tenant.Fee, error) {
	for _, item := range v.TermAt(day).Items {
		if item.ID == id {
			return item, nil
		}
	}
	return tenant.Fee{}, ErrUnclearBoundary
}

func buildSegments(v *tenant.Tenant, line *Line, begin, end Point, extra []Point) error {
	reading := begin
	usage := 0.0
	apply := func(next Point) error {
		fee, err := feeAt(v, line.Item.ID, readingDay(reading))
		if err != nil {
			return err
		}
		for _, term := range v.Terms {
			if term.EffectiveFrom <= readingDay(reading) || term.EffectiveFrom >= readingDay(next) {
				continue
			}
			price, err := feeAt(v, line.Item.ID, term.EffectiveFrom)
			if err != nil || !sameRate(price, fee) {
				return ErrUnclearBoundary
			}
		}
		m := MeterReading{PreviousReading: &reading.Value, CurrentReading: next.Value}
		if err := m.CalculateUsage(meteritem.CalcTypeDifference); err != nil {
			return err
		}
		amount, err := m.CalculateFee(fee.UnitPrice)
		if err != nil {
			return err
		}
		if amount > meteritem.MaxFixedAmount-line.Fee {
			return ErrFeeOverflow
		}
		usage += *m.UsageAmount
		line.Fee += amount
		line.Segments = append(
			line.Segments,
			Segment{
				From:      reading.At,
				To:        next.At,
				Previous:  reading.Value,
				Current:   next.Value,
				Usage:     *m.UsageAmount,
				UnitPrice: fee.UnitPrice,
				Amount:    amount,
			},
		)
		reading = next
		if next.NewBaseline != nil {
			reading.Value = *next.NewBaseline
		}
		return nil
	}
	for _, change := range extra {
		if !change.At.After(begin.At) || change.At.After(end.At) {
			continue
		}
		if line.Gap {
			return ErrUnclearBoundary
		}
		if err := apply(change); err != nil {
			return err
		}
	}
	if err := apply(end); err != nil {
		return err
	}
	line.Usage = &usage
	return nil
}

// ConnectOpening keeps vacant usage off the incoming lease. Same-day moves
// reuse one reading and one timestamp on both sides of the handover.
func ConnectOpening(p *Point, previous []tenant.Handover) error {
	for _, last := range previous {
		if p.ItemID != last.ItemID {
			continue
		}
		if p.Date == last.Date {
			if p.Value != last.Value {
				return ErrSharedPoint
			}
			p.SharedPointID, p.At = last.ID, last.At
		} else {
			m := MeterReading{PreviousReading: &last.Value, CurrentReading: p.Value}
			if err := m.CalculateUsage(meteritem.CalcTypeDifference); err != nil {
				return err
			}
			p.Vacancy = m.UsageAmount
		}
		break
	}
	return nil
}
