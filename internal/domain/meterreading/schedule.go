package meterreading

import (
	"sort"
	"time"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
)

var location = time.FixedZone("Asia/Shanghai", 8*60*60)

func readingDay(p Point) string {
	if p.At.IsZero() {
		return p.Date
	}
	return p.At.In(location).Format(time.DateOnly)
}

func sameRate(a, b tenant.Fee) bool {
	return a.Unit == b.Unit && a.CalcType == b.CalcType && a.UnitPrice == b.UnitPrice
}

func directBegin(v *tenant.Tenant, id int, end string) string {
	start := v.StartDate
	for _, term := range v.Terms {
		if term.EffectiveFrom >= end {
			break
		}
		fee, err := feeAt(v, id, term.EffectiveFrom)
		if err == nil && fee.CalcType == meteritem.CalcTypeDirect && start == "" {
			start = term.EffectiveFrom
		}
		if err != nil || fee.CalcType != meteritem.CalcTypeDirect {
			start = ""
		}
	}
	return start
}

// scheduledSlots follows actual occupancy. A custom last rent day only changes
// rent and fixed items, never the dates at which the meters must be read.
func scheduledSlots(v *tenant.Tenant, months []tenant.Month, latest map[string]Point) []*Slot {
	var slots []*Slot
	byKey := map[string]*Slot{}
	add := func(date, kind string, fee tenant.Fee) {
		if fee.CalcType == meteritem.CalcTypeFixed ||
			kind == Opening && fee.CalcType != meteritem.CalcTypeDifference {
			return
		}
		key := date + kind
		s := byKey[key]
		if s == nil {
			s = &Slot{Date: date, Kind: kind}
			slots = append(slots, s)
			byKey[key] = s
		}
		if s.Line(fee.ID) == nil {
			s.Lines = append(s.Lines, &Line{Item: fee})
		}
	}
	addDay := func(day, kind string) {
		for _, fee := range v.TermAt(tenant.DayBefore(day)).Items {
			add(day, kind, fee)
		}
	}
	for _, fee := range v.TermAt(v.StartDate).Items {
		add(v.StartDate, Opening, fee)
	}
	end := tenant.DayAfter(v.EndDate)
	if v.CheckoutDate == nil {
		for _, m := range months {
			addDay(m.Next, Regular)
		}
	} else {
		end = *v.CheckoutDate
		for i := 1; i < 120000; i++ {
			date := v.Anniversary(i)
			if len(date) != 10 || date >= end {
				break
			}
			addDay(date, Regular)
		}
		addDay(end, Closing)
	}
	// Keep already recorded short-period end readings after an extension.
	for _, p := range latest {
		if p.Kind != Regular || p.Date >= end || byKey[p.Date+Regular] != nil {
			continue
		}
		if p.Date == tenant.DayAfter(v.EndDate) {
			addDay(p.Date, Regular)
			continue
		}
		for _, renewal := range v.Renewals {
			if p.Date == tenant.DayAfter(renewal.PreviousEndDate) {
				addDay(p.Date, Regular)
				break
			}
		}
	}
	for index, term := range v.Terms {
		date := term.EffectiveFrom
		if index == 0 || date >= end {
			continue
		}
		previous := v.Terms[index-1]
		old, updated := map[int]tenant.Fee{}, map[int]tenant.Fee{}
		for _, item := range previous.Items {
			old[item.ID] = item
		}
		for _, item := range term.Items {
			updated[item.ID] = item
		}
		for _, before := range previous.Items {
			after, found := updated[before.ID]
			if !found || before.CalcType != after.CalcType ||
				before.CalcType == meteritem.CalcTypeDirect && !sameRate(before, after) {
				add(date, Regular, before)
				continue
			}
			if before.CalcType == meteritem.CalcTypeDifference && !sameRate(before, after) {
				if regular := byKey[date+Regular]; regular == nil ||
					regular.Line(before.ID) == nil {
					add(date, RateBoundary, after)
				}
			}
		}
		for _, item := range term.Items {
			if before, found := old[item.ID]; !found || item.CalcType != before.CalcType {
				add(date, Opening, item)
			}
		}
	}
	sort.SliceStable(slots, func(i, j int) bool { return slots[i].Date < slots[j].Date })
	return slots
}

// Validate newly inserted intermediate readings even before an end reading is
// available. Never let a later lease edit silently orphan a recorded point.
func validatePoints(latest map[string]Point, slots []*Slot) error {
	allowed := map[string]bool{}
	difference := map[int][]Point{}
	for _, slot := range slots {
		for _, line := range slot.Lines {
			key := Point{ItemID: line.Item.ID, Kind: slot.Kind, Date: slot.Date}.Key()
			allowed[key] = true
			if p, ok := latest[key]; ok && line.Item.CalcType == meteritem.CalcTypeDifference &&
				slot.Kind != RateBoundary {
				difference[p.ItemID] = append(difference[p.ItemID], p)
			}
		}
	}
	for key, p := range latest {
		if p.Kind == Replacement || p.Kind == RateBoundary {
			difference[p.ItemID] = append(difference[p.ItemID], p)
		} else if !allowed[key] {
			return ErrUnclearBoundary
		}
	}
	for _, rows := range difference {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].At.Before(rows[j].At) })
		var value float64
		for i, p := range rows {
			if i > 0 && p.Kind != Opening && p.Value < value {
				return ErrCurrentReadingDecreased
			}
			value = p.Value
			if p.Kind == Replacement {
				if p.NewBaseline == nil || *p.NewBaseline < 0 {
					return ErrInvalidPreviousReading
				}
				value = *p.NewBaseline
			}
		}
	}
	return nil
}
