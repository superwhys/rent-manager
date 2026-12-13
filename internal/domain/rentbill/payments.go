package rentbill

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/xerr"
)

const (
	Receipt       = "RECEIPT"
	Refund        = "REFUND"
	Reversal      = "REVERSAL"
	DepositReturn = "DEPOSIT_RETURN"
	Deduction     = "DEDUCTION"
	Offset        = "OFFSET"
	Transfer      = "TRANSFER"
	Restore       = "RESTORE"
)

var (
	ErrPaymentAmount  = xerr.New(209001, "请核对实收金额、各项分配和剩余应收")
	ErrPaidTime       = xerr.New(209002, "到账时间须有效且不能晚于现在")
	ErrPaymentSource  = xerr.New(209003, "未找到可更正的款项，或该款项已有后续处理")
	ErrRefundAmount   = xerr.New(209004, "金额超过原收款可退余额")
	ErrDepositBalance = xerr.New(209005, "请核对约定押金、实际收押和可用余额")
	ErrPaymentReason  = xerr.New(209006, "请填写原因，不超过 255 个字符")
	ErrChannel        = xerr.New(209007, "收款渠道无效")
)

type Payment struct {
	ID          int          `json:"id"`
	Kind        string       `json:"kind"`
	Amount      int          `json:"amount"`
	Channel     string       `json:"channel"`
	ActorID     string       `json:"actor_id"`
	OccurredAt  time.Time    `json:"occurred_at"`
	CreatedAt   time.Time    `json:"created_at"`
	OriginalID  int          `json:"original_id,omitempty"`
	Reason      string       `json:"reason,omitempty"`
	Allocations []Allocation `json:"allocations"`
}

// A zero bill ID designates the deposit balance. Internal transfers sum to zero.
type Allocation struct {
	BillID  int `json:"bill_id"`
	ItemID  int `json:"item_id"`
	Amount  int `json:"amount"`
	Version int `json:"version,omitempty"`
}

func validChannel(s string) bool {
	switch s {
	case "", "CASH", "BANK", "WECHAT", "ALIPAY", "OTHER":
		return true
	}
	return false
}

func validReason(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 255
}

func (b *Book) DepositBalance() int {
	total := 0
	for _, p := range b.Payments {
		for _, a := range p.Allocations {
			if a.BillID == 0 {
				total += a.Amount
			}
		}
	}
	return total
}

func (b *Book) FindPayment(id int) *Payment {
	for _, p := range b.Payments {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (p *Payment) Cash() (income, deposit int) {
	switch p.Kind {
	case Receipt, Refund, Reversal, DepositReturn:
		for _, a := range p.Allocations {
			if a.BillID == 0 {
				deposit += a.Amount
			} else {
				income += a.Amount
			}
		}
	}
	return
}

func (b *Book) post(p *Payment, now time.Time) error {
	deposit := b.DepositBalance()
	settled := map[*BillItem]int{}
	bills := map[*RentBill]bool{}
	for _, a := range p.Allocations {
		if a.BillID == 0 {
			deposit += a.Amount
			continue
		}
		bill := b.Bill(a.BillID)
		if bill == nil || bill.Status == StatusCancelled {
			return ErrBillChanged
		}
		item := bill.Item(a.ItemID)
		if item == nil {
			return ErrBillChanged
		}
		settled[item] += a.Amount
		bills[bill] = true
	}
	if deposit < 0 || deposit > b.Lease.Deposit {
		return ErrDepositBalance
	}
	for item, delta := range settled {
		if delta < -item.Settled || delta > meteritem.MaxFixedAmount-item.Settled {
			return ErrPaymentAmount
		}
	}
	for item, delta := range settled {
		item.Settled += delta
	}
	for bill := range bills {
		if err := bill.Refresh(p.OccurredAt); err != nil {
			return err
		}
	}
	p.ID = -(len(b.Payments) + 1)
	p.CreatedAt = now
	b.Payments = append(b.Payments, p)
	return nil
}

// allocate consumes explicit line choices, or the oldest usage before future rent.
func (b *RentBill) allocate(amount, itemID int) ([]Allocation, error) {
	if b.Status == StatusCancelled || amount <= 0 || amount > b.Balance() {
		return nil, ErrPaymentAmount
	}
	items := append([]*BillItem(nil), b.Items...)
	sort.SliceStable(items, func(i, j int) bool {
		a, z := items[i].Original, items[j].Original
		if a.Kind != z.Kind && (a.Kind == "METER" || z.Kind == "METER") {
			return a.Kind == "METER"
		}
		if a.Start != z.Start {
			return a.Start < z.Start
		}
		return a.Kind == "RENT" && z.Kind != "RENT"
	})
	var rows []Allocation
	for _, line := range items {
		if itemID != 0 && line.ID != itemID {
			continue
		}
		n := min(amount, line.Amount-line.Settled)
		if n <= 0 {
			continue
		}
		rows = append(rows, Allocation{BillID: b.ID, ItemID: line.ID, Amount: n})
		amount -= n
		if amount == 0 {
			return rows, nil
		}
	}
	return nil, ErrPaymentAmount
}

func (b *Book) Receive(p *Payment, now time.Time) error {
	if p.Amount <= 0 || p.Amount > meteritem.MaxFixedAmount || len(p.Allocations) == 0 {
		return ErrPaymentAmount
	}
	if p.OccurredAt.IsZero() || p.OccurredAt.After(now) {
		return ErrPaidTime
	}
	if !validChannel(p.Channel) {
		return ErrChannel
	}
	if utf8.RuneCountInString(p.Reason) > 255 {
		return ErrPaymentReason
	}
	var rows []Allocation
	used := map[[2]int]bool{}
	allocated := map[int]int{}
	remaining := p.Amount
	deposit := 0
	for _, a := range p.Allocations {
		if a.Amount <= 0 || a.Amount > remaining {
			return ErrPaymentAmount
		}
		remaining -= a.Amount
		if a.BillID == 0 {
			if a.ItemID != 0 {
				return ErrPaymentAmount
			}
			deposit += a.Amount
			rows = append(rows, a)
			continue
		}
		bill := b.Bill(a.BillID)
		if bill == nil || a.Version != 0 && a.Version != bill.Version {
			return ErrBillChanged
		}
		allocated[bill.ID] += a.Amount
		if allocated[bill.ID] > bill.Balance() {
			return ErrPaymentAmount
		}
		parts, err := bill.allocate(a.Amount, a.ItemID)
		if err != nil {
			return err
		}
		for _, row := range parts {
			key := [2]int{row.BillID, row.ItemID}
			if used[key] {
				return ErrPaymentAmount
			}
			used[key] = true
			rows = append(rows, row)
		}
	}
	if remaining != 0 {
		return ErrPaymentAmount
	}
	// Refunding or offsetting a deposit never creates a new receivable.
	if deposit > 0 && deposit > b.Lease.Deposit-b.DepositReceived() {
		return ErrDepositBalance
	}
	p.Kind = Receipt
	p.Allocations = rows
	return b.post(p, now)
}

func (b *Book) UseDeposit(
	kind string,
	amount int,
	reason, channel, actor string,
	now time.Time,
) error {
	if amount <= 0 || amount > b.DepositBalance() {
		return ErrDepositBalance
	}
	if kind != Deduction && kind != DepositReturn {
		return ErrPaymentSource
	}
	if kind == DepositReturn && !validChannel(channel) {
		return ErrChannel
	}
	if !validReason(reason) {
		return ErrPaymentReason
	}
	return b.post(
		&Payment{
			Kind:        kind,
			Amount:      amount,
			Reason:      reason,
			OccurredAt:  now,
			Channel:     channel,
			ActorID:     actor,
			Allocations: []Allocation{{Amount: -amount}},
		},
		now,
	)
}

func (b *Book) Offset(id, amount int, actor string, now time.Time) error {
	bill := b.Bill(id)
	if bill == nil {
		return ErrNotFound
	}
	if amount <= 0 || amount > b.DepositBalance() {
		return ErrDepositBalance
	}
	parts, err := bill.allocate(amount, 0)
	if err != nil {
		return err
	}
	parts = append(parts, Allocation{Amount: -amount})
	return b.post(
		&Payment{Kind: Offset, Amount: amount, ActorID: actor, OccurredAt: now, Allocations: parts},
		now,
	)
}

func (b *Book) Transfer(from, to, amount int, actor string, now time.Time) error {
	return b.transferTo(from, to, 0, amount, actor, now)
}

func (b *Book) transferTo(from, to, itemID, amount int, actor string, now time.Time) error {
	source, target := b.Bill(from), b.Bill(to)
	if source == nil || target == nil || from == to || amount <= 0 || amount > source.Credit() {
		return ErrPaymentAmount
	}
	parts, err := target.allocate(amount, itemID)
	if err != nil {
		return err
	}
	unassigned := amount
	for _, line := range source.Items {
		delta := min(unassigned, line.Settled-line.Amount)
		if delta > 0 {
			parts = append(parts, Allocation{BillID: from, ItemID: line.ID, Amount: -delta})
			unassigned -= delta
		}
	}
	if unassigned != 0 {
		return ErrPaymentAmount
	}
	return b.post(
		&Payment{
			Kind:        Transfer,
			Amount:      amount,
			ActorID:     actor,
			OccurredAt:  now,
			Allocations: parts,
		},
		now,
	)
}

func (b *Book) Reverse(id int, reason, actor string, now time.Time) error {
	if !validReason(reason) {
		return ErrPaymentReason
	}
	p := b.FindPayment(id)
	if p == nil || p.Kind == Reversal || p.Kind == Restore {
		return ErrPaymentSource
	}
	found := false
	for _, q := range b.Payments {
		if q.ID == id {
			found = true
			continue
		}
		if q.OriginalID == id && (q.Kind != Refund || !b.reversed(q.ID)) {
			return ErrPaymentSource
		}
		if !found || q.Kind != Transfer || p.Kind != Receipt {
			continue
		}
		for _, source := range q.Allocations {
			if source.Amount >= 0 || b.remainingPart(q, source) == 0 {
				continue
			}
			for _, part := range p.Allocations {
				if part.BillID == source.BillID && part.ItemID == source.ItemID {
					return ErrPaymentSource
				}
			}
		}
	}
	kind := Reversal
	if p.Kind == Deduction || p.Kind == Transfer || p.Kind == Offset {
		kind = Restore
	}
	reverse := &Payment{
		Kind:       kind,
		OriginalID: id,
		OccurredAt: p.OccurredAt,
		Amount:     p.Amount,
		Channel:    p.Channel,
		Reason:     reason,
		ActorID:    actor,
	}
	for _, a := range p.Allocations {
		a.Amount = -a.Amount
		reverse.Allocations = append(reverse.Allocations, a)
	}
	return b.post(reverse, now)
}

func (b *Book) Refund(id, amount int, reason, actor string, now time.Time) error {
	return b.RefundBill(id, 0, amount, reason, actor, now)
}

// RefundBill restricts a combined receipt to one bill. A zero ID retains the original whole-receipt behavior.
func (b *Book) RefundBill(id, billID, amount int, reason, actor string, now time.Time) error {
	if !validReason(reason) {
		return ErrPaymentReason
	}
	p := b.FindPayment(id)
	if p == nil || p.Kind != Receipt {
		return ErrPaymentSource
	}
	if amount <= 0 || amount > p.Amount {
		return ErrRefundAmount
	}
	refund := &Payment{
		Kind:       Refund,
		Amount:     amount,
		OriginalID: id,
		ActorID:    actor,
		Reason:     reason,
		Channel:    p.Channel,
		OccurredAt: now,
	}
	// Return credits on their own lines before reopening a fully covered month.
	var covered []Allocation
	if b.reversed(id) {
		return ErrPaymentSource
	}
	for _, a := range p.Allocations {
		if a.BillID == 0 || billID != 0 && billID != a.BillID {
			continue
		}
		bill := b.Bill(a.BillID)
		if bill == nil {
			return ErrPaymentSource
		}
		item := bill.Item(a.ItemID)
		if item == nil {
			return ErrPaymentSource
		}
		left := min(item.Settled, b.remainingPart(p, a))
		n := min(left, amount, max(0, item.Settled-item.Amount))
		if n > 0 {
			refund.Allocations = append(
				refund.Allocations,
				Allocation{BillID: a.BillID, ItemID: a.ItemID, Amount: -n},
			)
			amount -= n
		}
		if left > n {
			covered = append(
				covered,
				Allocation{BillID: a.BillID, ItemID: a.ItemID, Amount: left - n},
			)
		}
	}
	for _, a := range covered {
		if amount == 0 {
			break
		}
		a.Amount = -min(amount, a.Amount)
		refund.Allocations = append(refund.Allocations, a)
		amount += a.Amount
	}
	if amount != 0 {
		return ErrRefundAmount
	}
	return b.post(refund, now)
}

// remainingPart is signed, so it tracks both sides of a partially reversed
// transfer. Another line's refund must not reduce this line's availability.
func (b *Book) remainingPart(p *Payment, a Allocation) int {
	left := a.Amount
	for _, q := range b.Payments {
		if q.OriginalID != p.ID {
			continue
		}
		if q.Kind == Reversal {
			return 0
		}
		if q.Kind != Restore && (q.Kind != Refund || b.reversed(q.ID)) {
			continue
		}
		for _, part := range q.Allocations {
			if part.BillID == a.BillID && part.ItemID == a.ItemID {
				left += part.Amount
			}
		}
	}
	return left
}

func (b *Book) reversed(id int) bool {
	for _, q := range b.Payments {
		if q.OriginalID == id && (q.Kind == Reversal || q.Kind == Restore) {
			return true
		}
	}
	return false
}

func (b *Book) Adjust(id, itemID, delta int, reason, actor string, now time.Time) error {
	bill := b.Bill(id)
	if bill == nil || bill.Status == StatusCancelled {
		return ErrNotFound
	}
	item := bill.Item(itemID)
	if item == nil || item.Waived || !validReason(reason) || delta == 0 || delta < -item.Amount ||
		delta > meteritem.MaxFixedAmount-bill.TotalAmount {
		return ErrInvalidAdjustment
	}
	item.Adjustments = append(
		item.Adjustments,
		Adjustment{At: now, ActorID: actor, Reason: reason, Delta: delta},
	)
	item.Amount += delta
	if err := bill.Refresh(now); err != nil {
		return err
	}
	return b.restoreCredit(bill, actor, now)
}

// Undo internal transfers before refunding cash. A deposit offset must never
// become an invented cash receipt merely because the charge was reduced.
func (b *Book) restoreCredit(bill *RentBill, actor string, now time.Time) error {
	for _, kind := range []string{Transfer, Offset} {
		for idx := len(b.Payments) - 1; idx >= 0 && bill.Credit() > 0; idx-- {
			p := b.Payments[idx]
			if p.Kind != kind {
				continue
			}
			restore := &Payment{
				Kind:       Restore,
				OriginalID: p.ID,
				ActorID:    actor,
				OccurredAt: now,
				Reason:     "费用调减恢复抵扣",
			}
			n := bill.Credit()
			for _, a := range p.Allocations {
				if a.BillID != bill.ID || a.Amount <= 0 || n == 0 {
					continue
				}
				item := bill.Item(a.ItemID)
				if item == nil {
					return ErrPaymentSource
				}
				part := min(n, b.remainingPart(p, a), item.Settled-item.Amount)
				if part > 0 {
					restore.Allocations = append(
						restore.Allocations,
						Allocation{BillID: a.BillID, ItemID: a.ItemID, Amount: -part},
					)
					n -= part
					restore.Amount += part
				}
			}
			if restore.Amount == 0 {
				continue
			}
			n = restore.Amount
			for _, a := range p.Allocations {
				if a.Amount >= 0 || n == 0 {
					continue
				}
				part := min(n, -b.remainingPart(p, a))
				if part <= 0 {
					continue
				}
				restore.Allocations = append(
					restore.Allocations,
					Allocation{BillID: a.BillID, ItemID: a.ItemID, Amount: part},
				)
				n -= part
			}
			if n != 0 {
				return ErrPaymentSource
			}
			if err := b.post(restore, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// DepositReceived totals actual deposits, net of corrected recording mistakes.
func (b *Book) DepositReceived() int {
	total := 0
	for _, p := range b.Payments {
		if p.Kind != Receipt || b.reversed(p.ID) {
			continue
		}
		for _, a := range p.Allocations {
			if a.BillID == 0 {
				total += a.Amount
			}
		}
	}
	return total
}

// RefundCredit records only money actually returned, against the original receipts.
func (b *Book) RefundCredit(billID, amount int, reason, actor string, now time.Time) error {
	bill := b.Bill(billID)
	if amount <= 0 || bill == nil || amount > bill.Credit() {
		return ErrRefundAmount
	}
	for i := len(b.Payments) - 1; i >= 0 && amount > 0; i-- {
		p := b.Payments[i]
		if p.Kind != Receipt || b.reversed(p.ID) {
			continue
		}
		n := 0
		for _, a := range p.Allocations {
			if a.BillID != billID {
				continue
			}
			line := bill.Item(a.ItemID)
			if line == nil {
				continue
			}
			available := b.remainingPart(p, a)
			n += max(0, min(available, line.Settled-line.Amount))
		}
		n = min(n, amount)
		if n > 0 {
			if err := b.RefundBill(p.ID, billID, n, reason, actor, now); err != nil {
				return err
			}
			amount -= n
		}
	}
	if amount > 0 {
		return ErrRefundAmount
	}
	return nil
}

func (b *Book) DepositReturned() int {
	total := 0
	for _, p := range b.Payments {
		if p.Kind == DepositReturn && !b.reversed(p.ID) {
			total += p.Amount
		}
	}
	return total
}
