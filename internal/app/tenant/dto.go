package tenant

import (
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	domaintenant "github.com/superwhys/rent-manager/internal/domain/tenant"
)

type UnitQuery struct {
	UnitID int `uri:"unit_id" json:"-" validate:"required,min=1"`
}

type TenantQuery struct {
	UnitQuery
	TenantID int `uri:"tenant_id" json:"-" validate:"required,min=1"`
}

type Details struct {
	Name          string `json:"name"`
	Phone         string `json:"phone"`
	StartDate     string `json:"start_date"`
	EndDate       string `json:"end_date"`
	MonthlyRent   *int   `json:"monthly_rent"`
	PaymentMonths int    `json:"rent_payment_months"`
	DepositMonths *int   `json:"deposit_months"`
	DepositAmount *int   `json:"deposit_amount"`
	Remark        string `json:"remark"`
}

type CreateCommand struct {
	UnitQuery
	RoomID int `json:"room_id"      validate:"min=1"`
	Details
	RequestID        string                 `json:"request_id"   validate:"max=64"`
	Openings         []domaintenant.Opening `json:"openings"`
	PreviewHash      string                 `json:"preview_hash"`
	CollectOnCheckIn bool                   `json:"collect_on_check_in,omitempty"`
	PaymentRemark    string                 `json:"payment_remark,omitempty" validate:"max=255"`
}

type ChangeCommand struct {
	TenantQuery
	Version int `json:"version" validate:"min=1"`
}

type UpdateCommand struct {
	ChangeCommand
	Details
}

type RenewCommand struct {
	RequestID string `json:"request_id"          validate:"required,max=64"`
	Reason    string `json:"reason"              validate:"max=255"`
	ChangeCommand
	EndDate       string `json:"end_date"`
	MonthlyRent   *int   `json:"monthly_rent"`
	PaymentMonths int    `json:"rent_payment_months"`
	EffectiveFrom string `json:"effective_from"`
	RefreshItems  bool   `json:"refresh_items"`
	PreviewHash   string `json:"preview_hash"`
}

type PreviewCommand struct {
	AdjustTerms bool   `json:"adjust_terms"`
	Reason      string `json:"reason"         validate:"max=255"`
	CreateCommand
	ExistingID    int    `json:"tenant_id"`
	Version       int    `json:"version"`
	EffectiveFrom string `json:"effective_from"`
	RefreshItems  bool   `json:"refresh_items"`
}

type Preview struct {
	PaymentChangeDate string                  `json:"payment_change_date,omitempty"`
	Handover          []domaintenant.Handover `json:"handover,omitempty"`
	Changes           []rentbill.Change       `json:"changes,omitempty"`
	ReviewRequired    bool                    `json:"review_required"`
	Term              domaintenant.Term       `json:"term"`
	DepositAmount     int                     `json:"deposit_amount"`
	FirstTotal        int                     `json:"first_total"`
	NextRentDate      string                  `json:"next_rent_date"`
	NextReadingDate   string                  `json:"next_reading_date"`
	Months            []domaintenant.Month    `json:"months"`
	Hash              string                  `json:"preview_hash"`
}

type Response struct {
	Details
	ID              int                    `json:"id"`
	Version         int                    `json:"version"`
	UnitID          int                    `json:"unit_id"`
	RoomID          int                    `json:"room_id"`
	RoomNo          string                 `json:"room_no"`
	Renewals        []domaintenant.Renewal `json:"renewals"`
	Terms           []domaintenant.Term    `json:"terms"`
	CheckoutDate    *string                `json:"checkout_date"`
	LastRentDate    string                 `json:"last_rent_date"`
	Refund          *int                   `json:"refund"`
	CheckoutRemark  string                 `json:"checkout_remark"`
	NextRentDate    string                 `json:"next_rent_date"`
	NextReadingDate string                 `json:"next_reading_date"`
}

func ToResponse(v *domaintenant.Tenant) Response {
	day := domaintenant.Today()
	if v.CheckoutDate != nil {
		day = *v.CheckoutDate
	}
	term := v.TermAt(day)
	rentDate, readingDate := v.NextDates(domaintenant.DayAfter(day))
	return Response{
		ID:      v.ID,
		Version: v.Version,
		UnitID:  v.UnitID,
		RoomID:  v.RoomID,
		RoomNo:  v.RoomNo,
		Details: Details{
			Name:          v.Name,
			Phone:         v.Phone,
			StartDate:     v.StartDate,
			EndDate:       v.EndDate,
			MonthlyRent:   &term.MonthlyRent,
			PaymentMonths: v.PaymentMonthsAt(day),
			DepositMonths: v.DepositMonths,
			DepositAmount: &v.Deposit,
			Remark:        v.Remark,
		},
		Renewals:        v.Renewals,
		Terms:           v.Terms,
		CheckoutDate:    v.CheckoutDate,
		LastRentDate:    v.LastRentDate,
		Refund:          v.Refund,
		CheckoutRemark:  v.CheckoutRemark,
		NextRentDate:    rentDate,
		NextReadingDate: readingDate,
	}
}
