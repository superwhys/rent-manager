package billing

import (
	"testing"
	"time"

	"github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
)

func TestPrepaidCheckout(t *testing.T) {
	now := time.Date(2026, 12, 25, 14, 0, 0, 0, shanghai)
	for _, tc := range []struct {
		name               string
		paid, credit, owed int
	}{
		{"付清三个月", 930000, 514000, 0},
		{"实际只付两个月", 620000, 204000, 0},
		{"只付一个月", 310000, 0, 106000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &tenant.Tenant{
				ID:        1,
				RoomID:    1,
				Version:   1,
				StartDate: "2026-11-15",
				EndDate:   "2027-11-14",
				Deposit:   310000,
				Terms: []tenant.Term{
					{
						EffectiveFrom: "2026-11-15",
						MonthlyRent:   310000,
						PaymentMonths: 3,
						Items: []tenant.Fee{
							{
								ID:        8,
								Code:      "电费",
								CalcType:  meteritem.CalcTypeDifference,
								UnitPrice: 100,
							},
						},
					},
				},
			}
			b := &rentbill.Book{Lease: v, Points: []meterreading.Point{
				{
					ItemID:  8,
					Kind:    meterreading.Opening,
					Date:    v.StartDate,
					At:      now.AddDate(0, -1, -10),
					Value:   100,
					Version: 1,
				},
				{
					ItemID:  8,
					Kind:    meterreading.Regular,
					Date:    "2026-12-15",
					At:      now.AddDate(0, 0, -10),
					Value:   100,
					Version: 1,
				},
			}}
			plan, err := b.Plan()
			if err != nil {
				t.Fatal(err)
			}
			bill, err := b.Issue(plan.Groups[0], "", now)
			if err != nil {
				t.Fatal(err)
			}
			bill.ID = 1
			for i, line := range bill.Items {
				line.ID = i + 1
			}
			if err := b.Receive(
				&rentbill.Payment{
					Amount:     tc.paid + v.Deposit,
					Channel:    "CASH",
					OccurredAt: now,
					Allocations: []rentbill.Allocation{
						{BillID: 1, Amount: tc.paid},
						{Amount: v.Deposit},
					},
				},
				now,
			); err != nil {
				t.Fatal(err)
			}
			s := &Service{now: func() time.Time { return now }}
			cmd := &CheckoutCommand{
				Version:        1,
				Date:           "2026-12-25",
				LastRentDate:   "2026-12-24",
				Readings:       []ReadingInput{{ItemID: 8, Value: new(160.0)}},
				TransferCredit: true,
			}
			quote, err := s.prepareCheckout(
				b,
				access{actor: "owner", Scope: rentbill.Scope{Owner: "owner"}},
				cmd,
			)
			if err != nil {
				t.Fatal(err)
			}
			if quote.Credit != tc.credit || quote.Outstanding != tc.owed ||
				quote.DepositBalance != 310000 ||
				bill.TotalAmount != 410000 {
				t.Fatalf("结算结果 %+v, 原账单 %+v", quote, bill)
			}
		})
	}
}

func TestCheckoutDepositsAndCash(t *testing.T) {
	now := time.Date(2026, 12, 15, 19, 0, 0, 0, shanghai)
	s := &Service{now: func() time.Time { return now }}
	owner := access{actor: "owner", Scope: rentbill.Scope{Owner: "owner"}}
	for _, tc := range []struct {
		name                                                    string
		rent, nov, dec, offset, deduction, returned, owed, cash int
	}{
		{"押金不足抵欠款", 203000, 0, 0, 200000, 0, 0, 3000, 0},
		{"跨月收款、抵扣、扣款和退押", 220000, 100000, 50000, 70000, 10000, 120000, 0, -70000},
		{"保留全额欠款并如实退押", 203000, 0, 0, 0, 0, 200000, 203000, -200000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &tenant.Tenant{
				ID:        1,
				RoomID:    1,
				Version:   1,
				StartDate: "2026-11-15",
				EndDate:   "2026-12-14",
				Deposit:   200000,
				Terms: []tenant.Term{
					{EffectiveFrom: "2026-11-15", PaymentMonths: 1, MonthlyRent: tc.rent},
				},
			}
			b := &rentbill.Book{Lease: v}
			plan, err := b.Plan()
			if err != nil {
				t.Fatal(err)
			}
			nov := now.AddDate(0, -1, 0)
			bill, err := b.Issue(plan.Groups[0], "", nov)
			if err != nil {
				t.Fatal(err)
			}
			bill.ID, bill.Items[0].ID = 1, 1
			collect := func(amount int, at time.Time, id int) {
				p := &rentbill.Payment{
					Amount:      amount,
					Channel:     "BANK",
					OccurredAt:  at,
					Allocations: []rentbill.Allocation{{BillID: id, Amount: amount}},
				}
				if err := b.Receive(p, now); err != nil {
					t.Fatal(err)
				}
				p.ID = len(b.Payments)
			}
			collect(v.Deposit, nov, 0)
			if tc.nov > 0 {
				collect(tc.nov, nov, 1)
			}
			if tc.dec > 0 {
				collect(tc.dec, now, 1)
			}
			cmd := &CheckoutCommand{
				Version:         v.Version,
				Date:            "2026-12-15",
				DepositRefund:   tc.returned,
				Deduction:       tc.deduction,
				DeductionReason: "维修",
				Channel:         "BANK",
			}
			if tc.offset > 0 {
				cmd.Offsets = []rentbill.Allocation{{BillID: 1, Amount: tc.offset}}
			}
			result, err := s.prepareCheckout(b, owner, cmd)
			if err != nil {
				t.Fatal(err)
			}
			if result.Outstanding != tc.owed || result.Pending != (tc.owed > 0) ||
				result.DepositBalance != 0 ||
				bill.Settled != tc.rent-tc.owed {
				t.Fatalf("结果 %+v 单据 %+v", result, bill)
			}
			cash := 0
			for _, p := range b.Payments {
				if p.OccurredAt.Month() != time.December {
					continue
				}
				in, deposit := p.Cash()
				cash += in + deposit
			}
			if cash != tc.cash {
				t.Errorf("12 月净变动 %d，期望 %d", cash, tc.cash)
			}
		})
	}
}

func TestPartialMonthProratesRentAndFixedButKeepsMeasuredUsage(t *testing.T) {
	now := time.Date(2026, 12, 25, 14, 0, 0, 0, shanghai)
	v := &tenant.Tenant{
		ID:        1,
		Version:   1,
		RoomID:    1,
		StartDate: "2026-12-15",
		EndDate:   "2027-12-14",
		Deposit:   200000,
		Terms: []tenant.Term{{
			EffectiveFrom: "2026-12-15", PaymentMonths: 1, MonthlyRent: 310000, Items: []tenant.Fee{
				{ID: 1, Code: "物业", CalcType: meteritem.CalcTypeFixed, UnitPrice: 3100},
				{ID: 2, Code: "电费", CalcType: meteritem.CalcTypeDifference, UnitPrice: 100},
			},
		}},
	}
	b := &rentbill.Book{
		Lease: v,
		Points: []meterreading.Point{
			{
				ItemID:  2,
				Date:    v.StartDate,
				Value:   0,
				Kind:    meterreading.Opening,
				At:      now.AddDate(0, 0, -10),
				Version: 1,
			},
		},
	}
	plan, err := b.Plan()
	if err != nil {
		t.Fatal(err)
	}
	bill, err := b.Issue(plan.Groups[0], "", now)
	if err != nil {
		t.Fatal(err)
	}
	bill.ID = 1
	for i, item := range bill.Items {
		item.ID = i + 1
	}
	if bill.TotalAmount != 313100 {
		t.Fatal(bill)
	}
	if err := b.Receive(
		&rentbill.Payment{
			Amount:      513100,
			OccurredAt:  now,
			Channel:     "CASH",
			Allocations: []rentbill.Allocation{{BillID: 1, Amount: 313100}, {Amount: v.Deposit}},
		},
		now,
	); err != nil {
		t.Fatal(err)
	}
	s := &Service{now: func() time.Time { return now }}
	req := &CheckoutCommand{
		Version:        1,
		Date:           "2026-12-25",
		Readings:       []ReadingInput{{ItemID: 2, Value: new(60.0)}},
		TransferCredit: true,
	}
	result, err := s.prepareCheckout(
		b,
		access{actor: "owner", Scope: rentbill.Scope{Owner: "owner"}},
		req,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Days != 10 || result.Credit != 206100 ||
		result.Credit+result.DepositBalance != 406100 ||
		bill.BaseRent != 100000 ||
		bill.FixedFee != 1000 ||
		result.Transferred != 6000 ||
		result.Outstanding != 0 {
		t.Fatalf("不完整月有误 %+v", result)
	}
}
