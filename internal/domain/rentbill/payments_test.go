package rentbill

import (
	"errors"
	"testing"
	"time"

	"github.com/superwhys/rent-manager/internal/domain/meterreading"
)

func TestPaymentAndReversal(t *testing.T) {
	b := newBook(3)
	now := time.Now()
	b.Points = []meterreading.Point{
		readPoint("2026-01-15", 0),
		readPoint("2026-02-15", 60),
		readPoint("2026-03-15", 100),
		readPoint("2026-04-15", 180),
	}
	plan, _ := b.Plan()
	invoice, _ := b.Issue(plan.Group("2026-04-15"), "", now)
	invoice.ID = 1
	for i, l := range invoice.Items {
		l.ID = i + 1
	}
	for _, amount := range []int{0, -10, 608001} {
		if err := b.Receive(
			&Payment{
				Amount:      amount,
				OccurredAt:  now,
				Channel:     "CASH",
				Allocations: []Allocation{{BillID: 1, Amount: amount}},
			},
			now,
		); err == nil {
			t.Fatal("invalid amount", amount)
		}
	}
	r := &Payment{
		Amount:      208000,
		OccurredAt:  now.Add(time.Hour),
		Channel:     "WECHAT",
		Allocations: []Allocation{{BillID: 1, Amount: 208000}},
	}
	if err := b.Receive(r, now); !errors.Is(err, ErrPaidTime) {
		t.Fatal(err)
	}
	r.OccurredAt = now
	if err := b.Receive(r, now); err != nil {
		t.Fatal(err)
	}
	if invoice.Balance() != 400000 || invoice.Status != StatusUnpaid || len(r.Allocations) != 2 ||
		r.Allocations[0].Amount != 8000 ||
		r.Allocations[1].Amount != 200000 {
		t.Fatalf("%+v %+v", invoice, r)
	}
	r.ID = 11
	if err := b.Reverse(11, "录错", "owner", now); err != nil {
		t.Fatal(err)
	}
	if invoice.Balance() != 608000 || invoice.Settled != 0 {
		t.Fatal(invoice)
	}
	if err := b.Reverse(11, "录错", "owner", now); err == nil {
		t.Fatal("重复冲正")
	}
}

func TestDepositAndRefund(t *testing.T) {
	b := newBook(1)
	now := time.Now()
	plan, _ := b.Plan()
	bill, _ := b.Issue(plan.Group("2026-01-15"), "", now)
	bill.ID = 1
	bill.Items[0].ID = 5
	if err := b.Receive(
		&Payment{
			Amount:      200000,
			Channel:     "CASH",
			OccurredAt:  now,
			Allocations: []Allocation{{Amount: 200000}},
		},
		now,
	); err != nil {
		t.Fatal(err)
	}
	if err := b.Offset(1, 200000, "owner", now); err != nil {
		t.Fatal(err)
	}
	if b.DepositBalance() != 0 || bill.Balance() != 0 {
		t.Fatal(bill)
	}
	if err := b.Adjust(1, 5, -20000, "减租", "owner", now); err != nil {
		t.Fatal(err)
	}
	if b.DepositBalance() != 20000 || bill.Credit() != 0 || bill.Settled != 180000 {
		t.Fatal(b.DepositBalance(), bill)
	}
	if err := b.UseDeposit(DepositReturn, 20000, "退押", "CASH", "owner", now); err != nil {
		t.Fatal(err)
	}
	if b.DepositBalance() != 0 {
		t.Fatal(b.DepositBalance())
	}
	if err := b.UseDeposit(DepositReturn, 1, "退押", "CASH", "owner", now); err == nil {
		t.Fatal("重复退押")
	}
}

func TestDepositReturnDoesNotReopenCollection(t *testing.T) {
	b := newBook(1)
	now := time.Now()
	collect := func(n int) error {
		return b.Receive(&Payment{Amount: n, OccurredAt: now, Allocations: []Allocation{{Amount: n}}}, now)
	}
	if err := collect(10000); err != nil {
		t.Fatal(err)
	}
	if err := collect(b.Lease.Deposit - 10000); err != nil {
		t.Fatal(err)
	}
	if err := b.UseDeposit(DepositReturn, 10000, "退押", "", "owner", now); err != nil {
		t.Fatal(err)
	}
	if err := collect(10000); !errors.Is(err, ErrDepositBalance) {
		t.Fatal("退还部分押金后仍允许重复收押", err)
	}
	if b.DepositReceived() != b.Lease.Deposit || b.DepositBalance() != b.Lease.Deposit-10000 {
		t.Fatal(b.Payments)
	}
}

func TestRefundBillIsLimitedToTargetOfCombinedReceipt(t *testing.T) {
	b := newBook(1)
	now := time.Now()
	plan, _ := b.Plan()
	for i := range 2 {
		bill, err := b.Issue(plan.Groups[i], "", now)
		if err != nil {
			t.Fatal(err)
		}
		bill.ID, bill.Items[0].ID = i+1, i+1
	}
	p := &Payment{Amount: 450000, OccurredAt: now, Allocations: []Allocation{
		{BillID: 1, Amount: 200000}, {BillID: 2, Amount: 200000}, {Amount: 50000},
	}}
	if err := b.Receive(p, now); err != nil {
		t.Fatal(err)
	}
	p.ID = 1
	if err := b.RefundBill(1, 2, 130000, "退款", "房东", now); err != nil {
		t.Fatal(err)
	}
	if b.Bill(1).Balance() != 0 || b.Bill(2).Balance() != 130000 || b.DepositBalance() != 50000 {
		t.Fatal("退款影响了其他账单或押金")
	}
	if err := b.RefundBill(1, 2, 70001, "退款", "房东", now); !errors.Is(err, ErrRefundAmount) {
		t.Fatal(err)
	}
}

func TestRefundDoesNotWaiveDebt(t *testing.T) {
	b := newBook(1)
	now := time.Now()
	plan, _ := b.Plan()
	bill, _ := b.Issue(plan.Group("2026-01-15"), "", now)
	bill.ID = 1
	bill.Items[0].ID = 1
	receipt := &Payment{
		Amount:      200000,
		Channel:     "BANK",
		OccurredAt:  now,
		Allocations: []Allocation{{BillID: 1, Amount: 200000}},
	}
	if err := b.Receive(receipt, now); err != nil {
		t.Fatal(err)
	}
	receipt.ID = 11
	if err := b.Refund(11, 10000, "原路退", "owner", now); err != nil || bill.Balance() != 10000 {
		t.Fatal(err, bill)
	}
	if err := b.Refund(11, 195000, "超退", "owner", now); err == nil {
		t.Fatal("超过可退金额")
	}
	if err := b.Reverse(11, "已退", "owner", now); err == nil {
		t.Fatal("重复撤销")
	}
}

func TestRefundPrefersTheReducedMonthAndHonorsReversedRefunds(t *testing.T) {
	b := newBook(3)
	now := time.Now()
	plan, _ := b.Plan()
	bill, _ := b.Issue(plan.Groups[0], "", now)
	bill.ID = 1
	for i, line := range bill.Items {
		line.ID = i + 1
	}
	receipt := &Payment{
		Amount:      600000,
		Channel:     "BANK",
		OccurredAt:  now,
		Allocations: []Allocation{{BillID: 1, Amount: 600000}},
	}
	if err := b.Receive(receipt, now); err != nil {
		t.Fatal(err)
	}
	receipt.ID = 12
	if err := b.Adjust(1, 3, -30000, "最后一个月少住", "owner", now); err != nil {
		t.Fatal(err)
	}
	if err := b.Refund(12, 30000, "原路退回", "owner", now); err != nil {
		t.Fatal(err)
	}
	if bill.Items[0].Settled != 200000 || bill.Items[2].Settled != 170000 {
		t.Fatalf("退错了月份 %+v", b.Payments[1])
	}
	if err := b.Reverse(b.Payments[1].ID, "未实际退回", "owner", now); err != nil {
		t.Fatal(err)
	}
	if err := b.Reverse(12, "原收款录错", "owner", now); err != nil {
		t.Fatal(err)
	}
	if bill.Balance() != 570000 {
		t.Fatal(bill)
	}
}

func TestPartialRestorationMatchesOffsetLines(t *testing.T) {
	b := newBook(3)
	b.Lease.Deposit = 600000
	now := time.Now()
	plan, _ := b.Plan()
	bill, _ := b.Issue(plan.Groups[0], "", now)
	bill.ID = 1
	for i, line := range bill.Items {
		line.ID = i + 1
	}
	if err := b.Receive(
		&Payment{
			Amount:      600000,
			Channel:     "CASH",
			OccurredAt:  now,
			Allocations: []Allocation{{Amount: 600000}},
		},
		now,
	); err != nil {
		t.Fatal(err)
	}
	if err := b.Offset(1, 600000, "owner", now); err != nil {
		t.Fatal(err)
	}
	for _, idx := range []int{3, 2, 3} {
		if err := b.Adjust(1, idx, -10000, "减收", "owner", now); err != nil {
			t.Fatal(err)
		}
	}
	if bill.Items[0].Settled != 200000 || bill.Items[1].Settled != 190000 ||
		bill.Items[2].Settled != 180000 ||
		b.DepositBalance() != 30000 {
		t.Fatalf("未按原抵扣行恢复 %+v", b.Payments[2].Allocations)
	}
}

func TestTwoReceiptsAndRejectedSplits(t *testing.T) {
	v := newBook(1)
	v.Lease.Terms[0].Items = nil
	v.Lease.Terms[0].MonthlyRent = 203000
	plan, err := v.Plan()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	bill, err := v.Issue(plan.Groups[0], "", now)
	if err != nil {
		t.Fatal(err)
	}
	bill.ID, bill.Items[0].ID = 1, 1
	receive := func(amount, portion int) error {
		return v.Receive(&Payment{
			Amount: amount, OccurredAt: now, Channel: "WECHAT",
			Allocations: []Allocation{{BillID: 1, Version: bill.Version, Amount: portion}},
		}, now)
	}
	if err = receive(200000, 200000); err != nil || bill.Balance() != 3000 {
		t.Fatal(err, bill)
	}
	for _, allocation := range [][2]int{{3000, 2900}, {3000, 3100}, {4000, 4000}, {0, 0}, {-1, -1}} {
		if err = receive(allocation[0], allocation[1]); !errors.Is(err, ErrPaymentAmount) {
			t.Fatal(allocation, err)
		}
	}
	if err = receive(
		3000,
		3000,
	); err != nil || bill.Balance() != 0 || bill.Status != StatusPaid ||
		len(v.Payments) != 2 {
		t.Fatal(err, bill)
	}
}
