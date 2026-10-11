package meteritem

import (
	"errors"
	"math"
	"testing"
)

func TestFixedMeterItemNormalizesMonthlyUnit(t *testing.T) {
	for _, unit := range []string{"", " 月 ", "次"} {
		t.Run(unit, func(t *testing.T) {
			item, err := NewMeterItem(CreateParams{
				AccountID: "owner", Code: " 物业费 ", Unit: unit,
				UnitPrice: 3500, CalcType: CalcTypeFixed,
			})
			if err != nil || item.Unit != "月" || item.Code != "物业费" || item.UnitPrice != 3500 {
				t.Fatalf("fixed item = %+v, %v", item, err)
			}
			if err := item.Update(UpdateParams{
				ID: 1, AccountID: "owner", Code: "物业费", Unit: unit,
				UnitPrice: 0, CalcType: CalcTypeFixed,
			}); err != nil || item.Unit != "月" || item.UnitPrice != 0 {
				t.Fatalf("updated fixed item = %+v, %v", item, err)
			}
		})
	}
}

func TestFixedMeterItemRejectsInvalidAmount(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		amount float64
	}{
		{name: "negative", amount: -1},
		{name: "fractional cent", amount: 0.1},
		{name: "NaN", amount: math.NaN()},
		{name: "positive infinity", amount: math.Inf(1)},
		{name: "negative infinity", amount: math.Inf(-1)},
		{name: "unsafe integer", amount: 1 << 53},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			_, err := NewMeterItem(CreateParams{
				AccountID: "owner", Code: "物业费", Unit: "月",
				UnitPrice: scenario.amount, CalcType: CalcTypeFixed,
			})
			if !errors.Is(err, ErrInvalidFixedAmount) {
				t.Fatalf("NewMeterItem(%v) error = %v, want ErrInvalidFixedAmount", scenario.amount, err)
			}
			item := &MeterItem{}
			err = item.Update(UpdateParams{
				ID: 1, AccountID: "owner", Code: "物业费", Unit: "月",
				UnitPrice: scenario.amount, CalcType: CalcTypeFixed,
			})
			if !errors.Is(err, ErrInvalidFixedAmount) {
				t.Fatalf("Update(%v) error = %v, want ErrInvalidFixedAmount", scenario.amount, err)
			}
		})
	}
}

func TestFixedMeterItemAcceptsSafeAmountBoundaries(t *testing.T) {
	for _, amount := range []float64{0, 1, MaxFixedAmount} {
		item, err := NewMeterItem(CreateParams{
			AccountID: "owner", Code: "物业费", UnitPrice: amount, CalcType: CalcTypeFixed,
		})
		if err != nil {
			t.Fatalf("NewMeterItem(%v) error = %v", amount, err)
		}
		got, err := item.FixedAmount()
		if err != nil || got != int(amount) {
			t.Fatalf("FixedAmount(%v) = %d, %v", amount, got, err)
		}
	}
}

func TestMeasuredMeterItemsPreserveFractionalUnitPrice(t *testing.T) {
	for _, calcType := range []string{CalcTypeDifference, CalcTypeDirect} {
		item, err := NewMeterItem(CreateParams{
			AccountID: "owner", Code: "水费", Unit: "吨", UnitPrice: 12.345, CalcType: calcType,
		})
		if err != nil || item.Unit != "吨" || item.UnitPrice != 12.345 {
			t.Fatalf("measured item = %+v, %v", item, err)
		}
	}
}
