package tenant

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Opening struct {
	MeterItemID int      `json:"meter_item_id"`
	Reading     *float64 `json:"reading"`
}

type Tenant struct {
	Floor        int
	ListingPrice int
	Openings     []Opening

	ID             int
	Version        int
	UnitID         int
	RoomID         int
	RoomNo         string
	Name           string
	Phone          string
	StartDate      string
	EndDate        string
	MonthlyRent    int
	Deposit        int
	DepositMonths  *int
	LastRentDate   string
	Terms          []Term
	Remark         string
	Renewals       []Renewal
	CheckoutDate   *string
	Refund         *int
	CheckoutRemark string
}

type Renewal struct {
	EffectiveFrom   string `json:"effective_from"`
	PaymentMonths   int    `json:"rent_payment_months"`
	Date            string `json:"date"`
	PreviousEndDate string `json:"previous_end_date"`
	EndDate         string `json:"end_date"`
	PreviousRent    int    `json:"previous_rent"`
	MonthlyRent     int    `json:"monthly_rent"`
}

var phonePattern = regexp.MustCompile(`^\+?[0-9() -]{6,31}$`)

func validDate(value string) bool {
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() > 0
}

func (v *Tenant) Validate(today string) error {
	v.Name, v.Phone = strings.TrimSpace(v.Name), strings.TrimSpace(v.Phone)
	if utf8.RuneCountInString(v.Name) > 64 ||
		strings.IndexFunc(v.Name, unicode.IsControl) >= 0 {
		return ErrName
	}
	digits := 0
	for _, r := range v.Phone {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	if v.Phone != "" && (digits < 6 || !phonePattern.MatchString(v.Phone)) {
		return ErrPhone
	}
	if !validDate(v.StartDate) || !validDate(v.EndDate) || v.StartDate > v.EndDate ||
		v.StartDate > today {
		return ErrDates
	}
	if v.MonthlyRent < 0 || v.Deposit < 0 || v.MonthlyRent >= 1<<53 || v.Deposit >= 1<<53 {
		return ErrAmount
	}
	v.Remark = strings.TrimSpace(v.Remark)
	if utf8.RuneCountInString(v.Remark) > 500 {
		return ErrRemark
	}
	return nil
}

func (v *Tenant) Renew(endDate string, rent int, today string) error {
	if v.CheckoutDate != nil {
		return ErrArchived
	}
	if !validDate(endDate) || endDate <= v.EndDate {
		return ErrRenew
	}
	if rent < 0 || rent >= 1<<53 {
		return ErrAmount
	}
	v.Renewals = append(
		v.Renewals,
		Renewal{
			Date:            today,
			PreviousEndDate: v.EndDate,
			EndDate:         endDate,
			PreviousRent:    v.TermAt(v.EndDate).MonthlyRent,
			MonthlyRent:     rent,
		},
	)
	v.EndDate = endDate
	return nil
}

func (v *Tenant) Checkout(date string, refund int, remark string, today string) error {
	if v.CheckoutDate != nil {
		return ErrArchived
	}
	if !validDate(date) || date < v.StartDate || date > today {
		return ErrCheckoutDate
	}
	if refund < 0 || refund > v.Deposit {
		return ErrRefund
	}
	remark = strings.TrimSpace(remark)
	if utf8.RuneCountInString(remark) > 500 {
		return ErrRemark
	}
	v.CheckoutDate, v.Refund, v.CheckoutRemark = &date, &refund, remark
	return nil
}
