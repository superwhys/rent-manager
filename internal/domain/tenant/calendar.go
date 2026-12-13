package tenant

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
)

// Fee is the agreed definition, independent of future catalog and room edits.
type Fee struct {
	ID        int     `json:"id"`
	Code      string  `json:"code"`
	Unit      string  `json:"unit"`
	CalcType  string  `json:"calc_type"`
	UnitPrice float64 `json:"unit_price"`
}

type Term struct {
	EffectiveFrom string `json:"effective_from"`
	MonthlyRent   int    `json:"monthly_rent"`
	PaymentMonths int    `json:"rent_payment_months"`
	PaymentFrom   int    `json:"payment_from"`
	Items         []Fee  `json:"items"`
	ActorID       string `json:"-"`
	Reason        string `json:"reason,omitempty"`
}

// A charge's service dates are inclusive. DueDate may precede Start for prepayments.
type Charge struct {
	Key        string `json:"source_key"`
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	MonthIndex int    `json:"month_index"`
	ItemID     int    `json:"meter_item_id,omitempty"`
	Start      string `json:"start_date"`
	End        string `json:"end_date"`
	DueDate    string `json:"due_date"`
	Amount     int    `json:"amount"`
	Rates      []Rate `json:"rates,omitempty"`
}

type Rate struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Monthly  int    `json:"monthly"`
	Days     int    `json:"days"`
	FullDays int    `json:"full_days"`
	Amount   int    `json:"amount"`
}

type Month struct {
	Index   int      `json:"index"`
	Start   string   `json:"start_date"`
	End     string   `json:"end_date"`
	Next    string   `json:"next_date"`
	Charges []Charge `json:"charges"`
}

func DepositAmount(rent int, months, amount *int) (int, error) {
	if rent < 0 || rent > meteritem.MaxFixedAmount {
		return 0, ErrAmount
	}
	if months == nil {
		if amount == nil || *amount < 0 || *amount > meteritem.MaxFixedAmount {
			return 0, ErrAmount
		}
		return *amount, nil
	}
	if *months < 0 || *months > meteritem.MaxFixedAmount || amount != nil ||
		(*months > 0 && rent > meteritem.MaxFixedAmount / *months) {
		return 0, ErrAmount
	}
	return *months * rent, nil
}

func (v *Tenant) TermAt(day string) Term {
	if len(v.Terms) == 0 {
		return Term{EffectiveFrom: v.StartDate, MonthlyRent: v.MonthlyRent, PaymentMonths: 1}
	}
	i := sort.Search(len(v.Terms), func(i int) bool { return v.Terms[i].EffectiveFrom > day })
	return v.Terms[max(0, i-1)]
}

func SnapshotFees(items []*meteritem.MeterItem) []Fee {
	fees := make([]Fee, 0, len(items))
	for _, item := range items {
		fees = append(
			fees,
			Fee{
				ID:        item.ID,
				Code:      item.Code,
				Unit:      item.Unit,
				CalcType:  item.CalcType,
				UnitPrice: item.UnitPrice,
			},
		)
	}
	sort.Slice(fees, func(i, j int) bool { return fees[i].ID < fees[j].ID })
	return fees
}

func (v *Tenant) monthIndex(day string) int {
	anchor, date := parseDay(v.StartDate), parseDay(day)
	n := (date.Year()-anchor.Year())*12 + int(date.Month()-anchor.Month())
	if boundary(anchor, n).After(date) {
		n--
	}
	return max(0, n)
}

func (v *Tenant) PaymentMonthsAt(day string) int {
	index := v.monthIndex(day)
	for i := len(v.Terms) - 1; i >= 0; i-- {
		if v.Terms[i].PaymentFrom <= index && v.Terms[i].EffectiveFrom <= day {
			return v.Terms[i].PaymentMonths
		}
	}
	return 1
}

// Rent may change mid-month. A change to the prepayment cadence waits for
// the first complete group after both the agreed start and any issued months.
func (v *Tenant) nextTerm(end, effective string, rent, months, through int) (Term, error) {
	prev := v.TermAt(v.EndDate)
	if v.CheckoutDate != nil {
		return Term{}, ErrArchived
	}
	if !validDate(effective) || effective > end || effective <= prev.EffectiveFrom {
		return Term{}, ErrEffectiveDate
	}
	if months <= 0 || months > meteritem.MaxFixedAmount {
		return Term{}, ErrPaymentMonths
	}
	if rent < 0 || rent > meteritem.MaxFixedAmount {
		return Term{}, ErrAmount
	}
	next := prev
	if months != prev.PaymentMonths {
		last := max(through, v.monthIndex(DayBefore(effective)))
		if last >= prev.PaymentFrom {
			next.PaymentFrom = prev.PaymentFrom + ((last-prev.PaymentFrom)/prev.PaymentMonths+1)*prev.PaymentMonths
		}
	}
	next.PaymentMonths, next.MonthlyRent, next.EffectiveFrom = months, rent, effective
	return next, nil
}

func (v *Tenant) Extend(end string, rent int, effective string, months int, today string) error {
	if !validDate(end) || end <= v.EndDate {
		return ErrRenew
	}
	if effective == "" {
		effective = DayAfter(v.EndDate)
	}
	next, err := v.nextTerm(end, effective, rent, months, v.monthIndex(v.EndDate))
	if err != nil {
		return err
	}
	if err := v.Renew(end, rent, today); err != nil {
		return err
	}
	change := &v.Renewals[len(v.Renewals)-1]
	change.PaymentMonths = months
	change.EffectiveFrom = effective
	next.Reason = "续租"
	if end <= today {
		next.Reason = "补录临时续住"
	}
	v.Terms = append(v.Terms, next)
	return nil
}

func (v *Tenant) AdjustTerms(
	effective string,
	rent, months, issuedThrough int,
	reason string,
) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 255 {
		return ErrChangeReason
	}
	next, err := v.nextTerm(v.EndDate, effective, rent, months, issuedThrough)
	if err != nil {
		return err
	}
	next.Reason = reason
	v.Terms = append(v.Terms, next)
	return nil
}

func parseDay(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
func DayAfter(day string) string  { return parseDay(day).AddDate(0, 0, 1).Format(time.DateOnly) }
func DayBefore(day string) string { return parseDay(day).AddDate(0, 0, -1).Format(time.DateOnly) }

// Always clamp from the original day. Advancing from February would cause drift.
func boundary(anchor time.Time, index int) time.Time {
	first := time.Date(anchor.Year(), anchor.Month()+time.Month(index), 1, 0, 0, 0, 0, time.UTC)
	days := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(anchor.Day(), days)-1)
}

func (v *Tenant) Anniversary(index int) string {
	return boundary(parseDay(v.StartDate), index).Format(time.DateOnly)
}

func (v *Tenant) paymentGroup(index int) int {
	for i := len(v.Terms) - 1; i >= 0; i-- {
		t := v.Terms[i]
		if t.PaymentFrom <= index {
			return index - (index-t.PaymentFrom)%t.PaymentMonths
		}
	}
	return index
}

func (v *Tenant) Calendar() ([]Month, error) {
	if !validDate(v.StartDate) || !validDate(v.EndDate) || v.StartDate > v.EndDate ||
		v.EndDate == "9999-12-31" {
		return nil, ErrDates
	}
	for i, t := range v.Terms {
		if t.PaymentMonths <= 0 || t.PaymentMonths > meteritem.MaxFixedAmount || t.PaymentFrom < 0 {
			return nil, ErrPaymentMonths
		}
		if t.MonthlyRent < 0 || t.MonthlyRent > meteritem.MaxFixedAmount {
			return nil, ErrAmount
		}
		if !validDate(t.EffectiveFrom) || i == 0 && t.EffectiveFrom != v.StartDate ||
			i > 0 && t.EffectiveFrom <= v.Terms[i-1].EffectiveFrom {
			return nil, ErrEffectiveDate
		}
	}
	anchor := parseDay(v.StartDate)
	last := v.EndDate
	if v.LastRentDate != "" {
		last = min(last, v.LastRentDate)
	}
	end := parseDay(last).AddDate(0, 0, 1)
	var months []Month
	totals := map[string]int{}
	for index, start := 0, anchor; start.Before(end); index++ {
		next := boundary(anchor, index+1)
		stop := next
		if end.Before(stop) {
			stop = end
		}
		m := Month{
			Index: index,
			Start: start.Format(time.DateOnly),
			End:   stop.AddDate(0, 0, -1).Format(time.DateOnly),
			Next:  stop.Format(time.DateOnly),
		}
		due := boundary(anchor, v.paymentGroup(index)).Format(time.DateOnly)
		// A renewal can complete a previously truncated prepaid group. Only its
		// uncovered portion becomes due when the extension begins.
		from := start
		days := int(next.Sub(start).Hours() / 24)
		for _, change := range v.Renewals {
			extension := DayAfter(change.PreviousEndDate)
			if extension >= m.Next {
				break
			}
			if extension > m.Start {
				v.addCharges(&m, from, parseDay(extension), due, days)
				from = parseDay(extension)
			}
			due = max(due, extension)
		}
		v.addCharges(&m, from, stop, due, days)
		m.calculateAmounts()
		for _, c := range m.Charges {
			if c.Amount < 0 || c.Amount > meteritem.MaxFixedAmount-totals[c.DueDate] {
				return nil, ErrAmount
			}
			totals[c.DueDate] += c.Amount
		}
		months = append(months, m)
		start = next
	}
	return months, nil
}

func (v *Tenant) addCharges(m *Month, from, stop time.Time, due string, days int) {
	start := from.Format(time.DateOnly)
	end := stop.AddDate(0, 0, -1).Format(time.DateOnly)
	rent := Charge{
		Key:        "rent/" + start,
		Kind:       "RENT",
		Label:      "房租",
		MonthIndex: m.Index,
		Start:      start,
		End:        end,
		DueDate:    due,
	}
	for begin := from; begin.Before(stop); {
		d := begin.Format(time.DateOnly)
		t := v.TermAt(d)
		until := stop
		for _, change := range v.Terms {
			if change.EffectiveFrom > d && change.EffectiveFrom <= end {
				until = parseDay(change.EffectiveFrom)
				break
			}
		}
		n := int(until.Sub(begin).Hours() / 24)
		rent.Rates = append(
			rent.Rates,
			Rate{
				From:     d,
				To:       until.AddDate(0, 0, -1).Format(time.DateOnly),
				Monthly:  t.MonthlyRent,
				Days:     n,
				FullDays: days,
			},
		)
		begin = until
	}
	m.Charges = append(m.Charges, rent)
	fixed := map[int]int{}
	for _, part := range rent.Rates {
		for _, item := range v.TermAt(part.From).Items {
			if item.CalcType != meteritem.CalcTypeFixed {
				continue
			}
			i, ok := fixed[item.ID]
			if !ok {
				i = len(m.Charges)
				fixed[item.ID] = i
				m.Charges = append(
					m.Charges,
					Charge{
						Key:        fmt.Sprintf("fixed/%d/%s", item.ID, start),
						Kind:       "FIXED",
						Label:      item.Code,
						ItemID:     item.ID,
						MonthIndex: m.Index,
						Start:      part.From,
						DueDate:    start,
					},
				)
			}
			line := &m.Charges[i]
			line.End = part.To
			part.Monthly = int(item.UnitPrice)
			line.Rates = append(line.Rates, part)
		}
	}
}

// 对同一租金月、同一收费项只舍入一次。续约补齐短月时，已开的前段保留原金额。
func (m *Month) calculateAmounts() {
	weighted := map[int]int64{}
	for i := range m.Charges {
		line := &m.Charges[i]
		for j := range line.Rates {
			rate := &line.Rates[j]
			days := int64(rate.FullDays)
			prev := weighted[line.ItemID]
			// 单价以分表示且不超过 53 位，乘以当月天数仍在 int64 范围内。
			next := prev + int64(rate.Monthly)*int64(rate.Days)
			rate.Amount = int((next+days/2)/days - (prev+days/2)/days)
			line.Amount += rate.Amount
			weighted[line.ItemID] = next
		}
	}
}

// NextDates returns the next scheduled rent and utility dates, even if earlier bills remain unpaid.
func (v *Tenant) NextDates(today string) (rent, reading string) {
	if v.CheckoutDate != nil {
		return
	}
	months, err := v.Calendar()
	if err != nil {
		return
	}
	for _, month := range months {
		for _, line := range month.Charges {
			if line.Kind == "RENT" && line.DueDate >= today && (rent == "" || line.DueDate < rent) {
				rent = line.DueDate
			}
		}
		if reading == "" && month.Next >= today {
			for _, fee := range v.TermAt(month.End).Items {
				if fee.CalcType != meteritem.CalcTypeFixed {
					reading = month.Next
					break
				}
			}
		}
		if rent != "" && reading != "" {
			return
		}
	}
	return
}

func Today() string {
	return time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format(time.DateOnly)
}
