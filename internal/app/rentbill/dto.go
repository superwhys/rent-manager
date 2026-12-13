package rentbill

import (
	"time"

	appcore "github.com/superwhys/rent-manager/internal/app"
	appmeteritem "github.com/superwhys/rent-manager/internal/app/meteritem"
	appmeterreading "github.com/superwhys/rent-manager/internal/app/meterreading"
	domainrentbill "github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
)

// RoomRentBillsQuery 是房间账单列表查询参数。
type RoomRentBillsQuery struct {
	appcore.Pagination

	RoomID      int    `uri:"room_id" validate:"required,min=1"`
	PeriodMonth string `                                                               form:"period_month"`
	Status      string `              validate:"omitempty,oneof=UNPAID PAID CANCELLED" form:"status"`
}

// UnitRentBillsQuery 是单元账单列表查询参数。
type UnitRentBillsQuery struct {
	appcore.Pagination

	UnitID      int    `uri:"unit_id" validate:"required,min=1"`
	PeriodMonth string `                                                               form:"period_month"`
	Status      string `              validate:"omitempty,oneof=UNPAID PAID CANCELLED" form:"status"`
}

// RentBillIDQuery 是账单 ID 路径参数。
type RentBillIDQuery struct {
	RentBillID int `uri:"rent_bill_id" validate:"required,min=1"`
}

// GenerateRoomRentBillCommand 是生成房间月度账单的请求参数。
type GenerateRoomRentBillCommand struct {
	RoomID      int     `uri:"room_id" validate:"required,min=1"`
	PeriodMonth string  `              validate:"required"       json:"period_month"`
	Remark      *string `                                        json:"remark"`
}

// GenerateUnitRentBillsCommand 是生成单元月度账单的请求参数。
type GenerateUnitRentBillsCommand struct {
	UnitID      int     `uri:"unit_id" validate:"required,min=1"`
	PeriodMonth string  `              validate:"required"       json:"period_month"`
	Remark      *string `                                        json:"remark"`
}

// MarkRentBillPaidCommand 是标记账单已收款的请求参数。
type MarkRentBillPaidCommand struct {
	ExpectedAmount *int       `json:"expected_amount" validate:"omitempty,min=0"`
	RentBillID     int        `                       validate:"required,min=1"  uri:"rent_bill_id"`
	PaidAt         *time.Time `json:"paid_at"`
}

// CancelRentBillCommand 是取消账单的请求参数。
type CancelRentBillCommand struct {
	ExpectedAmount *int    `json:"expected_amount" validate:"omitempty,min=0"`
	RentBillID     int     `                       validate:"required,min=1"  uri:"rent_bill_id"`
	Remark         *string `json:"remark"`
}

// GeneratedRentBills 表示生成账单的结果。
type GeneratedRentBills struct {
	Saved   []*domainrentbill.RentBill
	Skipped []*domainrentbill.RentBill
}

// RentBillResponse 是租金账单响应。
type RentBillResponse struct {
	TenantID      int        `json:"tenant_id"`
	Version       int        `json:"version"`
	RoomNo        string     `json:"room_no,omitempty"`
	ScheduledDate string     `json:"scheduled_date"`
	DueDate       string     `json:"due_date"`
	NotifiedDate  string     `json:"notified_date"`
	ReplacesID    int        `json:"replaces_id,omitempty"`
	Settled       int        `json:"settled_amount"`
	Balance       int        `json:"balance"`
	Credit        int        `json:"credit"`
	DaysOverdue   int        `json:"days_overdue"`
	FollowUpDate  string     `json:"follow_up_date,omitempty"`
	FollowUp      string     `json:"follow_up,omitempty"`
	ID            int        `json:"id"`
	RoomID        int        `json:"room_id"`
	PeriodMonth   string     `json:"period_month"`
	BaseRent      int        `json:"base_rent"`
	MeterFee      int        `json:"meter_fee"`
	FixedFee      int        `json:"fixed_fee"`
	TotalAmount   int        `json:"total_amount"`
	Status        string     `json:"status"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	Remark        *string    `json:"remark,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type RegenerationPreview struct {
	Amount      int    `json:"amount"`
	PreviewHash string `json:"preview_hash"`
}

type BillEntry struct {
	ID         int       `json:"id"`
	Kind       string    `json:"kind"`
	Channel    string    `json:"channel"`
	Amount     int       `json:"amount"`
	OccurredAt time.Time `json:"occurred_at"`
}

// RentBillDetailResponse 是账单详情，费用明细为开单时保存的快照；历史无快照账单返回 null。
type RentBillDetailResponse struct {
	UnitID         int                        `json:"unit_id,omitempty"`
	Regeneration   *RegenerationPreview       `json:"regeneration,omitempty"`
	PaymentMonths  int                        `json:"rent_payment_months"`
	DepositMonths  *int                       `json:"deposit_months,omitempty"`
	OtherBalance   int                        `json:"other_balance"`
	Cash           int                        `json:"cash"`
	Internal       int                        `json:"internal"`
	History        []BillEntry                `json:"history,omitempty"`
	FollowUps      []domainrentbill.FollowUp  `json:"follow_ups,omitempty"`
	ReviewRequired bool                       `json:"review_required"`
	Items          []*domainrentbill.BillItem `json:"items"`
	RentBillResponse
	MeterReadings []appmeterreading.MeterReadingLineResponse `json:"meter_readings"`
	FixedItems    []FixedItemResponse                        `json:"fixed_items"`
}

// FixedItemResponse 是开单时保存的固定计费明细。
type FixedItemResponse struct {
	MeterItemID int    `json:"meter_item_id"`
	Code        string `json:"code"`
	Amount      int    `json:"amount"`
}

// ToRentBillDetailResponse 将账单及其冻结抄表明细转换为响应。
func ToRentBillDetailResponse(bill *domainrentbill.RentBill) RentBillDetailResponse {
	response := RentBillDetailResponse{
		PaymentMonths:    bill.PaymentMonths,
		FollowUps:        bill.FollowUps,
		Items:            bill.Items,
		RentBillResponse: ToRentBillResponse(bill),
	}
	if bill.FixedItems != nil {
		response.FixedItems = make([]FixedItemResponse, 0, len(bill.FixedItems))
		for _, item := range bill.FixedItems {
			response.FixedItems = append(response.FixedItems, FixedItemResponse{
				MeterItemID: item.MeterItemID,
				Code:        item.Code,
				Amount:      item.Amount,
			})
		}
	}
	if bill.MeterReadings == nil {
		return response
	}
	response.MeterReadings = make(
		[]appmeterreading.MeterReadingLineResponse,
		0,
		len(bill.MeterReadings),
	)
	for _, snapshot := range bill.MeterReadings {
		current := snapshot.CurrentReading
		readingTime := snapshot.ReadingTime
		response.MeterReadings = append(
			response.MeterReadings,
			appmeterreading.MeterReadingLineResponse{
				ID:              snapshot.ID,
				RoomID:          snapshot.RoomID,
				PeriodMonth:     snapshot.PeriodMonth,
				MeterItem:       appmeteritem.ToMeterItemResponse(snapshot.MeterItem),
				PreviousReading: snapshot.PreviousReading,
				CurrentReading:  &current,
				UsageAmount:     snapshot.UsageAmount,
				ReadingTime:     &readingTime,
				ReaderID:        snapshot.ReaderID,
				Source:          snapshot.Source,
				Remark:          snapshot.Remark,
				Fee:             snapshot.Fee,
				IsRecorded:      snapshot.IsRecorded,
			},
		)
	}
	return response
}

// GeneratedRentBillsResponse 是账单生成响应。
type GeneratedRentBillsResponse struct {
	SavedBills   []RentBillResponse `json:"saved_bills"`
	SkippedBills []RentBillResponse `json:"skipped_bills"`
}

// ToRentBillResponse 将账单领域对象转换为响应。
func ToRentBillResponse(bill *domainrentbill.RentBill) RentBillResponse {
	return RentBillResponse{
		TenantID:      bill.TenantID,
		Version:       bill.Version,
		RoomNo:        bill.RoomNo,
		ScheduledDate: bill.ScheduledDate,
		DueDate:       bill.DueDate,
		NotifiedDate:  bill.NotifiedDate,
		ReplacesID:    bill.ReplacesID,
		Settled:       bill.Settled,
		Balance:       bill.Balance(),
		Credit:        bill.Credit(),
		DaysOverdue:   bill.DaysOverdue(tenant.Today()),
		FollowUpDate:  bill.FollowUpDate,
		FollowUp:      bill.FollowUp,
		ID:            bill.ID,
		RoomID:        bill.RoomID,
		PeriodMonth:   bill.PeriodMonth,
		BaseRent:      bill.BaseRent,
		MeterFee:      bill.MeterFee,
		FixedFee:      bill.FixedFee,
		TotalAmount:   bill.TotalAmount,
		Status:        bill.Status,
		PaidAt:        bill.PaidAt,
		Remark:        bill.Remark,
		CreatedAt:     bill.CreatedAt,
		UpdatedAt:     bill.UpdatedAt,
	}
}

// ToRentBillListResponse 将账单列表转换为响应。
func ToRentBillListResponse(bills []*domainrentbill.RentBill) []RentBillResponse {
	responses := make([]RentBillResponse, 0, len(bills))
	for _, bill := range bills {
		responses = append(responses, ToRentBillResponse(bill))
	}
	return responses
}

// ToGeneratedRentBillsResponse 将生成结果转换为响应。
func ToGeneratedRentBillsResponse(result *GeneratedRentBills) GeneratedRentBillsResponse {
	return GeneratedRentBillsResponse{
		SavedBills:   ToRentBillListResponse(result.Saved),
		SkippedBills: ToRentBillListResponse(result.Skipped),
	}
}
