package models

import "time"

type RentBill struct {
	ID                int         `gorm:"column:id;type:bigint;primaryKey;autoIncrement"`
	CreatedAt         time.Time   `gorm:"column:created_at;not null;autoCreateTime;<-:create"`
	UpdatedAt         time.Time   `gorm:"column:updated_at;not null;autoUpdateTime"`
	DeletedAt         *time.Time  `gorm:"column:deleted_at"`
	PeriodMonth       string      `gorm:"column:period_month;type:varchar(255);not null;uniqueIndex:bill_issuance,priority:2;index:rentbill_period_month"`
	TenantID          int         `gorm:"column:tenant_id;type:bigint;not null;index:bill_tenant_date,priority:1"`
	ScheduledDate     string      `gorm:"column:scheduled_date;type:char(10);not null;index:bill_tenant_date,priority:2"`
	IssueKey          string      `gorm:"column:issue_key;type:varchar(64);not null;uniqueIndex:bill_issuance,priority:3"`
	RoomNo            string      `gorm:"column:room_no;type:varchar(255);not null"`
	Version           int         `gorm:"column:version;type:bigint;not null;default:1"`
	NotifiedDate      string      `gorm:"column:notified_date;type:char(10);not null"`
	DueDate           string      `gorm:"column:due_date;type:char(10);not null;index"`
	Settled           int         `gorm:"column:settled;type:bigint;not null"`
	ReplacesID        int         `gorm:"column:replaces_id;type:bigint;not null"`
	PaymentMonths     int         `gorm:"column:rent_payment_months;type:bigint;not null;default:1"`
	FollowUpsJSON     *string     `gorm:"column:follow_ups;type:json"`
	FollowUpDate      string      `gorm:"column:follow_up_date;type:char(10);not null"`
	FollowUp          string      `gorm:"column:follow_up;type:varchar(255);not null"`
	Items             []*BillItem `gorm:"foreignKey:BillID;references:ID"`
	BaseRent          int         `gorm:"column:base_rent;type:bigint;not null;default:0"`
	MeterFee          int         `gorm:"column:meter_fee;type:bigint;not null;default:0"`
	MeterReadingsJSON *string     `gorm:"column:meter_readings;type:json"`
	FixedFee          int         `gorm:"column:fixed_fee;type:bigint;not null;default:0"`
	FixedItemsJSON    *string     `gorm:"column:fixed_items;type:json"`
	TotalAmount       int         `gorm:"column:total_amount;type:bigint;not null;default:0"`
	Status            string      `gorm:"column:status;type:enum('UNPAID','PAID','CANCELLED');not null;default:UNPAID;index:rentbill_status"`
	PaidAt            *time.Time  `gorm:"column:paid_at"`
	Remark            *string     `gorm:"column:remark;type:varchar(255)"`
	RoomID            int         `gorm:"column:room_id;type:bigint;not null;uniqueIndex:bill_issuance,priority:1"`
	Room              *Room       `gorm:"foreignKey:RoomID;constraint:rent_bills_rooms_rent_bills,OnDelete:NO ACTION"`
}

func (RentBill) TableName() string {
	return "rent_bills"
}
