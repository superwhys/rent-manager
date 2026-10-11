package rentbill

import (
	"errors"
	"testing"
	"time"
)

func TestGenerateRentBillCalculatesTotal(t *testing.T) {
	bill, err := GenerateRentBill(GenerateParams{
		RoomID:      1,
		PeriodMonth: "2026-06",
		BaseRent:    100000,
		MeterFee:    1234,
	})
	if err != nil {
		t.Fatalf("GenerateRentBill() error = %v", err)
	}
	if bill.TotalAmount != 101234 {
		t.Fatalf("total amount = %d, want 101234", bill.TotalAmount)
	}
	if bill.Status != StatusUnpaid {
		t.Fatalf("status = %q, want %q", bill.Status, StatusUnpaid)
	}
}

func TestGenerateRentBillAcceptsMaximumSafeTotal(t *testing.T) {
	const maximumSafeAmount = 1<<53 - 1
	bill, err := GenerateRentBill(GenerateParams{
		RoomID: 1, PeriodMonth: "2026-10",
		BaseRent: 100000, MeterFee: 600, FixedFee: maximumSafeAmount - 100600,
	})
	if err != nil || bill.TotalAmount != maximumSafeAmount {
		t.Fatalf("maximum safe bill = %+v, %v", bill, err)
	}
}

func TestGenerateRentBillRejectsUnsafeTotalBeforeIntegerOverflow(t *testing.T) {
	const maximumSafeAmount = 1<<53 - 1
	maxInt := int(^uint(0) >> 1)
	for _, scenario := range []struct {
		name     string
		baseRent int
		meterFee int
		fixedFee int
	}{
		{name: "rent plus fixed exceeds safe amount", baseRent: 1, fixedFee: maximumSafeAmount},
		{name: "meter plus fixed exceeds safe amount", meterFee: 1, fixedFee: maximumSafeAmount},
		{name: "maximum integer rent", baseRent: maxInt},
		{name: "maximum integer meter fee", meterFee: maxInt},
		{name: "maximum integer fixed fee", fixedFee: maxInt},
		{name: "addition wraps negative", baseRent: maxInt, fixedFee: 1},
		{name: "addition wraps positive", baseRent: maxInt, meterFee: maxInt, fixedFee: maxInt},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			bill, err := GenerateRentBill(GenerateParams{
				RoomID: 1, PeriodMonth: "2026-10", BaseRent: scenario.baseRent,
				MeterFee: scenario.meterFee, FixedFee: scenario.fixedFee,
			})
			if !errors.Is(err, ErrInvalidTotalAmount) || bill != nil {
				t.Fatalf("unsafe bill = %+v, %v, want ErrInvalidTotalAmount", bill, err)
			}
		})
	}
}

func TestRentBillMarkPaidPreservesLegacyLargeAmount(t *testing.T) {
	const legacyAmount = 1 << 53
	bill := &RentBill{
		ID: 1, RoomID: 1, PeriodMonth: "2026-09", Status: StatusUnpaid,
		BaseRent: legacyAmount, TotalAmount: legacyAmount,
	}
	paidAt := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	if err := bill.MarkPaid(paidAt); err != nil {
		t.Fatal(err)
	}
	if bill.Status != StatusPaid || bill.BaseRent != legacyAmount || bill.TotalAmount != legacyAmount ||
		bill.PaidAt == nil || !bill.PaidAt.Equal(paidAt) {
		t.Fatalf("legacy bill changed during payment = %+v", bill)
	}
}

func TestRentBillMarkPaid(t *testing.T) {
	bill, err := GenerateRentBill(GenerateParams{
		RoomID:      1,
		PeriodMonth: "2026-06",
		BaseRent:    100000,
	})
	if err != nil {
		t.Fatalf("GenerateRentBill() error = %v", err)
	}
	paidAt := time.Now()
	if err := bill.MarkPaid(paidAt); err != nil {
		t.Fatalf("MarkPaid() error = %v", err)
	}
	if bill.Status != StatusPaid {
		t.Fatalf("status = %q, want %q", bill.Status, StatusPaid)
	}
	if bill.PaidAt == nil || !bill.PaidAt.Equal(paidAt) {
		t.Fatalf("paid at = %v, want %v", bill.PaidAt, paidAt)
	}
}

func TestRentBillCancelRejectsPaidBill(t *testing.T) {
	paidAt := time.Now()
	bill, err := NewRentBill(CreateParams{
		RoomID:      1,
		PeriodMonth: "2026-06",
		BaseRent:    100000,
		Status:      StatusPaid,
		PaidAt:      &paidAt,
	})
	if err != nil {
		t.Fatalf("NewRentBill() error = %v", err)
	}
	err = bill.Cancel()
	if !errors.Is(err, ErrAlreadyPaid) {
		t.Fatalf("error = %v, want ErrAlreadyPaid", err)
	}
}

func TestRentBillMarkPaidRejectsCancelledBill(t *testing.T) {
	bill, err := NewRentBill(CreateParams{
		RoomID:      1,
		PeriodMonth: "2026-06",
		BaseRent:    100000,
		Status:      StatusCancelled,
	})
	if err != nil {
		t.Fatalf("NewRentBill() error = %v", err)
	}
	err = bill.MarkPaid(time.Now())
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("error = %v, want ErrCancelled", err)
	}
}
