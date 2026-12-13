package billing

import (
	"time"

	apiBill "github.com/superwhys/rent-manager/internal/app/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/meterreading"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
)

type Unit struct {
	UnitID int `uri:"unit_id" json:"-" validate:"required,min=1"`
}
type Room struct {
	RoomID int `uri:"room_id" json:"-" validate:"required,min=1"`
}
type Lease struct {
	Unit
	TenantID int `uri:"tenant_id" json:"-" validate:"required,min=1"`
}
type Range struct {
	Month string `form:"period_month" json:"period_month"`
	From  string `form:"from_date"    json:"from_date"`
	To    string `form:"to_date"      json:"to_date"`
}

type BillQuery struct {
	Unit
	BillFilters
	RoomID int `form:"room_id" json:"room_id" validate:"min=0"`
}

type RoomBillQuery struct {
	Room
	BillFilters
}

type BillFilters struct {
	Range
	TenantID int    `form:"tenant_id" json:"tenant_id" validate:"min=0"`
	Status   string `form:"status"                     validate:"omitempty,oneof=UNPAID PAID CANCELLED PARTIAL OVERDUE CREDIT"`
	FeeKind  string `form:"fee_kind"  json:"fee_kind"  validate:"omitempty,oneof=RENT METER FIXED"`
	Limit    int    `form:"limit"                      validate:"min=0"`
	Offset   int    `form:"offset"                     validate:"min=0"`
}

type BillPage struct {
	Bills       []apiBill.RentBillResponse `json:"bills"`
	Total       int                        `json:"total"`
	Amount      int                        `json:"amount"`
	Settled     int                        `json:"settled"`
	Outstanding int                        `json:"outstanding"`
	Credit      int                        `json:"credit"`
}

type Due struct {
	FeeKind         string `json:"fee_kind,omitempty"`
	Floor           *int   `json:"floor,omitempty"`
	DepositMonths   *int   `json:"deposit_months,omitempty"`
	PreviousBalance int    `json:"previous_balance"`
	rentbill.Group
	TenantID      int    `json:"tenant_id"`
	RoomID        int    `json:"room_id"`
	RoomNo        string `json:"room_no,omitempty"`
	PaymentMonths int    `json:"rent_payment_months"`
	PreviewHash   string `json:"preview_hash"`
	Review        bool   `json:"review"`
}

type Selection struct {
	FeeKind      string `json:"fee_kind"       validate:"omitempty,oneof=RENT METER FIXED"`
	TenantID     int    `json:"tenant_id"      validate:"min=1"`
	RoomID       int    `json:"room_id"        validate:"min=1"`
	Date         string `json:"scheduled_date" validate:"required"`
	PreviewHash  string `json:"preview_hash"   validate:"required"`
	AllowMissing bool   `json:"allow_missing"`
}

type GenerateCommand struct {
	Unit
	RequestID  string      `json:"request_id" validate:"required,max=64"`
	Selections []Selection `json:"selections" validate:"required,min=1,dive"`
	Remark     string      `json:"remark"     validate:"max=255"`
}

type IssueResult struct {
	rentbill.Result
	RoomID int    `json:"room_id"`
	Date   string `json:"scheduled_date"`
	Error  string `json:"error,omitempty"`
}

type BillAction struct {
	ID           int    `uri:"rent_bill_id" json:"-"              validate:"required,min=1"`
	RequestID    string `                   json:"request_id"     validate:"required,max=64"`
	Version      int    `                   json:"version"        validate:"min=1"`
	Reason       string `                   json:"reason"         validate:"max=255"`
	ItemID       int    `                   json:"item_id"`
	Delta        int    `                   json:"delta"`
	Waive        bool   `                   json:"waive"`
	NotifiedDate string `                   json:"notified_date"`
	DueDate      string `                   json:"due_date"`
	FollowUpDate string `                   json:"follow_up_date"`
	PreviewHash  string `                   json:"preview_hash"`
}

type PaymentCommand struct {
	Unit
	TenantID     int                   `json:"tenant_id"      validate:"min=1"`
	RequestID    string                `json:"request_id"     validate:"required,max=64"`
	Channel      string                `json:"channel"`
	Amount       int                   `json:"amount"`
	OccurredAt   *time.Time            `json:"occurred_at"`
	Reason       string                `json:"reason"         validate:"max=255"`
	Allocations  []rentbill.Allocation `json:"allocations"`
	Action       string                `json:"action"`
	Revision     string                `json:"revision"`
	SourceBillID int                   `json:"source_bill_id"`
	TargetBillID int                   `json:"target_bill_id"`
}
type PaymentCorrection struct {
	ID        int    `uri:"payment_id" json:"-"          validate:"min=1"`
	RequestID string `                 json:"request_id" validate:"required,max=64"`
	Amount    int    `                 json:"amount"`
	Revision  string `                 json:"revision"   validate:"required"`
	Reason    string `                 json:"reason"     validate:"required,max=255"`
}

type Account struct {
	ReviewRequired  bool                             `json:"review_required"`
	TenantID        int                              `json:"tenant_id"`
	RoomID          int                              `json:"room_id"`
	Revision        string                           `json:"revision"`
	Bills           []apiBill.RentBillDetailResponse `json:"bills"`
	Payments        []*rentbill.Payment              `json:"payments"`
	DepositBalance  *int                             `json:"deposit_balance,omitempty"`
	DepositAmount   *int                             `json:"deposit_amount,omitempty"`
	DepositReceived *int                             `json:"deposit_received,omitempty"`
	Settlements     []rentbill.Settlement            `json:"settlements,omitempty"`
	Outstanding     int                              `json:"outstanding"`
	Credit          int                              `json:"credit"`
	Changes         []rentbill.Change                `json:"changes"`
	Reviews         []*rentbill.MeterReview          `json:"reviews,omitempty"`
}

type ReadingQuery struct {
	Unit
	Range
	IncludeVacant bool `form:"include_vacant_records"`
}
type RoomReadingQuery struct {
	Room
	TenantID int    `form:"tenant_id"      validate:"min=1"`
	Date     string `form:"scheduled_date" validate:"required"`
	Kind     string `form:"kind"`
}

type ReadingInput struct {
	ItemID      int        `json:"meter_item_id"   validate:"min=1"`
	Value       *float64   `json:"current_reading" validate:"required,min=0"`
	At          *time.Time `json:"reading_time"`
	NewBaseline *float64   `json:"new_baseline"`
	Remark      string     `json:"remark"          validate:"max=255"`
	Combined    bool       `json:"combine_gap"`
}

type ReadingCommand struct {
	ConfirmHandover bool `json:"confirm_handover"`
	DeferReview     bool `json:"defer_review"`
	Room
	TenantID       int            `json:"tenant_id"        validate:"min=1"`
	Date           string         `json:"scheduled_date"`
	Kind           string         `json:"kind"`
	Inputs         []ReadingInput `json:"readings"         validate:"omitempty,dive"`
	Revision       string         `json:"revision"         validate:"required"`
	ReviewID       int            `json:"review_id"`
	Reject         bool           `json:"reject"`
	TransferCredit bool           `json:"transfer_credit"`
	ConfirmChanges bool           `json:"confirm_changes"`
	RequestID      string         `json:"request_id"`
	PreviewHash    string         `json:"preview_hash"`
}
type HandoverPreview struct {
	TenantID int                  `json:"tenant_id"`
	Revision string               `json:"revision"`
	Openings []meterreading.Point `json:"openings"`
	Changes  []rentbill.Change    `json:"changes"`
}

type ReadingPreview struct {
	Handover     *HandoverPreview     `json:"handover,omitempty"`
	Transferable int                  `json:"transferable"`
	Points       []meterreading.Point `json:"points"`
	Changes      []rentbill.Change    `json:"changes"`
	Extra        []rentbill.Snapshot  `json:"extra"`
	Review       bool                 `json:"requires_review"`
	Hash         string               `json:"preview_hash"`
}
