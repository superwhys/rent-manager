package rentbill

import (
	"strings"
	"time"

	domainmeteritem "github.com/superwhys/rent-manager/internal/domain/meteritem"
)

type FollowUp struct {
	ActorID string    `json:"actor_id"`
	Date    string    `json:"date"`
	At      time.Time `json:"at"`
	Note    string    `json:"note"`
}

type RentBill struct {
	PaymentMonths int
	FollowUps     []FollowUp
	TenantID      int
	RoomNo        string
	Version       int
	ScheduledDate string
	DueDate       string
	NotifiedDate  string
	ReplacesID    int
	FollowUpDate  string
	FollowUp      string
	Settled       int
	Items         []*BillItem
	ID            int
	RoomID        int
	PeriodMonth   string
	BaseRent      int
	MeterFee      int
	MeterReadings []MeterReadingSnapshot
	FixedFee      int
	FixedItems    []FixedItemSnapshot
	TotalAmount   int
	Status        string
	PaidAt        *time.Time
	Remark        *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	DeletedAt     *time.Time
}

func NewRentBill(params CreateParams) (*RentBill, error) {
	bill := &RentBill{
		RoomID:      params.RoomID,
		PeriodMonth: strings.TrimSpace(params.PeriodMonth),
		BaseRent:    params.BaseRent,
		MeterFee:    params.MeterFee,
		FixedFee:    params.FixedFee,
		Status:      normalizeStatus(params.Status),
		PaidAt:      params.PaidAt,
		Remark:      normalizeRemark(params.Remark),
	}
	bill.CalculateTotal()
	if err := bill.Validate(); err != nil {
		return nil, err
	}
	return bill, nil
}

func GenerateRentBill(params GenerateParams) (*RentBill, error) {
	if params.BaseRent >= 0 && params.MeterFee >= 0 && params.FixedFee >= 0 &&
		(params.BaseRent > domainmeteritem.MaxFixedAmount ||
			params.MeterFee > domainmeteritem.MaxFixedAmount-params.BaseRent ||
			params.FixedFee > domainmeteritem.MaxFixedAmount-params.BaseRent-params.MeterFee) {
		return nil, ErrInvalidTotalAmount
	}
	bill, err := NewRentBill(CreateParams{
		RoomID:      params.RoomID,
		PeriodMonth: params.PeriodMonth,
		BaseRent:    params.BaseRent,
		MeterFee:    params.MeterFee,
		FixedFee:    params.FixedFee,
		Status:      StatusUnpaid,
		Remark:      params.Remark,
	})
	if err != nil {
		return nil, err
	}
	bill.MeterReadings = params.MeterReadings
	bill.FixedItems = params.FixedItems
	return bill, nil
}

func (b *RentBill) Update(params UpdateParams) error {
	b.ID = params.ID
	b.RoomID = params.RoomID
	b.PeriodMonth = strings.TrimSpace(params.PeriodMonth)
	b.BaseRent = params.BaseRent
	b.MeterFee = params.MeterFee
	b.FixedFee = params.FixedFee
	b.Status = normalizeStatus(params.Status)
	b.PaidAt = params.PaidAt
	b.Remark = normalizeRemark(params.Remark)
	b.CalculateTotal()
	return b.Validate()
}

func (b *RentBill) Validate() error {
	if b.RoomID <= 0 {
		return ErrRoomRequired
	}
	if b.PeriodMonth == "" {
		return ErrPeriodMonthRequired
	}
	if !isValidPeriodMonth(b.PeriodMonth) {
		return ErrInvalidPeriodMonth
	}
	if b.BaseRent < 0 {
		return ErrInvalidBaseRent
	}
	if b.MeterFee < 0 {
		return ErrInvalidMeterFee
	}
	if b.FixedFee < 0 {
		return ErrInvalidFixedFee
	}
	if b.TotalAmount < 0 {
		return ErrInvalidTotalAmount
	}
	switch b.Status {
	case StatusUnpaid, StatusPaid, StatusCancelled:
	default:
		return ErrInvalidStatus
	}
	if b.Status == StatusPaid && b.PaidAt == nil {
		return ErrPaidAtRequired
	}
	return nil
}

func (b *RentBill) CalculateTotal() {
	b.TotalAmount = b.BaseRent + b.MeterFee + b.FixedFee
}

func (b *RentBill) MarkPaid(paidAt time.Time) error {
	if b.Status == StatusCancelled {
		return ErrCancelled
	}
	if b.Status == StatusPaid {
		return ErrAlreadyPaid
	}
	if paidAt.IsZero() {
		return ErrPaidAtRequired
	}
	b.Status = StatusPaid
	b.PaidAt = &paidAt
	return nil
}

func (b *RentBill) Cancel() error {
	if b.Status == StatusPaid {
		return ErrAlreadyPaid
	}
	b.Status = StatusCancelled
	return nil
}

func isValidPeriodMonth(periodMonth string) bool {
	_, err := time.Parse("2006-01", periodMonth)
	return err == nil
}

func normalizeStatus(status string) string {
	status = strings.TrimSpace(status)
	if status == "" {
		return StatusUnpaid
	}
	return status
}

func normalizeRemark(remark *string) *string {
	if remark == nil {
		return nil
	}
	value := strings.TrimSpace(*remark)
	if value == "" {
		return nil
	}
	return &value
}
