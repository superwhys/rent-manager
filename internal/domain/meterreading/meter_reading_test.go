package meterreading

import (
	"errors"
	"testing"
	"time"

	domainmeteritem "github.com/superwhys/rent-manager/internal/domain/meteritem"
)

func TestMeterReadingCalculateDifferenceUsage(t *testing.T) {
	previous := 100.0
	reading, err := NewMeterReading(CreateParams{
		RoomID:          1,
		MeterItemID:     2,
		PeriodMonth:     "2026-06",
		PreviousReading: &previous,
		CurrentReading:  126.5,
		ReadingTime:     time.Now(),
	})
	if err != nil {
		t.Fatalf("NewMeterReading() error = %v", err)
	}

	if err := reading.CalculateUsage(domainmeteritem.CalcTypeDifference); err != nil {
		t.Fatalf("CalculateUsage() error = %v", err)
	}
	if reading.UsageAmount == nil || *reading.UsageAmount != 26.5 {
		t.Fatalf("usage amount = %v, want 26.5", reading.UsageAmount)
	}
	fee, err := reading.CalculateFee(100)
	if err != nil {
		t.Fatalf("CalculateFee() error = %v", err)
	}
	if fee != 2650 {
		t.Fatalf("fee = %d, want 2650", fee)
	}
}

func TestMeterReadingCalculateDirectUsage(t *testing.T) {
	reading, err := NewMeterReading(CreateParams{
		RoomID:         1,
		MeterItemID:    2,
		PeriodMonth:    "2026-06",
		CurrentReading: 12.5,
		ReadingTime:    time.Now(),
	})
	if err != nil {
		t.Fatalf("NewMeterReading() error = %v", err)
	}

	if err := reading.CalculateUsage(domainmeteritem.CalcTypeDirect); err != nil {
		t.Fatalf("CalculateUsage() error = %v", err)
	}
	if reading.UsageAmount == nil || *reading.UsageAmount != 12.5 {
		t.Fatalf("usage amount = %v, want 12.5", reading.UsageAmount)
	}
	fee, err := reading.CalculateFee(123)
	if err != nil {
		t.Fatalf("CalculateFee() error = %v", err)
	}
	if fee != 1538 {
		t.Fatalf("fee = %d, want 1538", fee)
	}
}

func TestMeterReadingRejectInvalidPeriodMonth(t *testing.T) {
	_, err := NewMeterReading(CreateParams{
		RoomID:         1,
		MeterItemID:    2,
		PeriodMonth:    "2026-13",
		CurrentReading: 10,
		ReadingTime:    time.Now(),
	})
	if !errors.Is(err, ErrInvalidPeriodMonth) {
		t.Fatalf("error = %v, want ErrInvalidPeriodMonth", err)
	}
}

func TestDifferenceReadingRequiresPreviousReading(t *testing.T) {
	reading, err := NewMeterReading(CreateParams{
		RoomID:         1,
		MeterItemID:    2,
		PeriodMonth:    "2026-06",
		CurrentReading: 10,
		ReadingTime:    time.Now(),
	})
	if err != nil {
		t.Fatalf("NewMeterReading() error = %v", err)
	}

	err = reading.CalculateUsage(domainmeteritem.CalcTypeDifference)
	if !errors.Is(err, ErrPreviousReadingRequired) {
		t.Fatalf("error = %v, want ErrPreviousReadingRequired", err)
	}
}

func TestDifferenceReadingRejectsDecreasedCurrentReading(t *testing.T) {
	previous := 20.0
	reading, err := NewMeterReading(CreateParams{
		RoomID:          1,
		MeterItemID:     2,
		PeriodMonth:     "2026-06",
		PreviousReading: &previous,
		CurrentReading:  10,
		ReadingTime:     time.Now(),
	})
	if err != nil {
		t.Fatalf("NewMeterReading() error = %v", err)
	}

	err = reading.CalculateUsage(domainmeteritem.CalcTypeDifference)
	if !errors.Is(err, ErrCurrentReadingDecreased) {
		t.Fatalf("error = %v, want ErrCurrentReadingDecreased", err)
	}
}

func TestCalculateFeeRejectsOverflow(t *testing.T) {
	r := &MeterReading{UsageAmount: new(1e200)}
	if _, err := r.CalculateFee(1e200); err == nil {
		t.Fatal("overflow accepted")
	}
}

func TestMeterFeeRoundsDecimalHalfCentUp(t *testing.T) {
	for _, tc := range []struct {
		name              string
		start, end, price float64
		want              int
	}{
		{"小数差值", 2.2, 2.3, 105, 11},
		{"非整数分单价", 0, 1.005, 100, 101},
		{"略低于半分", 0, 1.004999, 100, 100},
		{"零用量", 32.1, 32.1, 0.123, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reading := &MeterReading{PreviousReading: &tc.start, CurrentReading: tc.end}
			if err := reading.CalculateUsage(domainmeteritem.CalcTypeDifference); err != nil {
				t.Fatal(err)
			}
			fee, err := reading.CalculateFee(tc.price)
			if err != nil || fee != tc.want {
				t.Fatalf("fee = %d, %v, want %d", fee, err, tc.want)
			}
		})
	}
}
