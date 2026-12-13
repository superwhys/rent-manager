package rentbill

import "time"

type CreateParams struct {
	RoomID      int
	PeriodMonth string
	BaseRent    int
	MeterFee    int
	FixedFee    int
	Status      string
	PaidAt      *time.Time
	Remark      *string
}

type GenerateParams struct {
	RoomID        int
	PeriodMonth   string
	BaseRent      int
	MeterFee      int
	MeterReadings []MeterReadingSnapshot
	FixedFee      int
	FixedItems    []FixedItemSnapshot
	Remark        *string
}

type UpdateParams struct {
	ID          int
	RoomID      int
	PeriodMonth string
	BaseRent    int
	MeterFee    int
	FixedFee    int
	Status      string
	PaidAt      *time.Time
	Remark      *string
}

type ListQuery struct {
	FeeKind         string
	TenantID        int
	FromDate        string
	ToDate          string
	SummaryOnly     bool
	UnitID          int
	RoomID          int
	PeriodMonth     string
	PeriodMonthFrom string
	PeriodMonthTo   string
	Status          string
	Limit           int
	Offset          int
}

type SaveGeneratedBillsResult struct {
	Saved   []*RentBill
	Skipped []*RentBill
}
