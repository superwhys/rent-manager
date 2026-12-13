package models

import "time"

// Tenant 保存一次入住的租客及租约。退租只归档，历史记录不随下次入住变更。
type Tenant struct {
	ID             int           `gorm:"column:id;type:bigint;primaryKey;autoIncrement"`
	CreatedAt      time.Time     `gorm:"column:created_at;not null;autoCreateTime;<-:create"`
	UpdatedAt      time.Time     `gorm:"column:updated_at;not null;autoUpdateTime"`
	Version        int           `gorm:"column:version;type:bigint;not null;default:1"`
	RoomID         int           `gorm:"column:room_id;type:bigint;not null;index:tenant_room_checkout,priority:1"`
	Name           string        `gorm:"column:name;type:varchar(64);not null"`
	Phone          string        `gorm:"column:phone;type:varchar(32);not null"`
	StartDate      string        `gorm:"column:start_date;type:char(10);not null"`
	EndDate        string        `gorm:"column:end_date;type:char(10);not null;index:tenant_end_date"`
	MonthlyRent    int           `gorm:"column:monthly_rent;type:bigint;not null"`
	Deposit        int           `gorm:"column:deposit_amount;type:bigint;not null"`
	DepositMonths  *int          `gorm:"column:deposit_months;type:bigint"`
	LastRentDate   string        `gorm:"column:last_rent_date;type:char(10);not null"`
	Terms          []*TenantTerm `gorm:"foreignKey:TenantID;references:ID"`
	Remark         string        `gorm:"column:remark;type:varchar(500);not null"`
	RenewalsJSON   string        `gorm:"column:renewals;type:json;not null"`
	CheckoutDate   *string       `gorm:"column:checkout_date;type:char(10);index:tenant_room_checkout,priority:2"`
	Refund         *int          `gorm:"column:refund;type:bigint"`
	CheckoutRemark string        `gorm:"column:checkout_remark;type:varchar(500);not null"`
	Room           *Room         `gorm:"foreignKey:RoomID;constraint:tenants_rooms,OnDelete:NO ACTION"`
}

func (Tenant) TableName() string { return "tenants" }
