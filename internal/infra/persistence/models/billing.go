package models

import "time"

type TenantTerm struct {
	ID            int       `gorm:"column:id;type:bigint;primaryKey;autoIncrement"`
	TenantID      int       `gorm:"column:tenant_id;type:bigint;not null;uniqueIndex:lease_effective"`
	EffectiveFrom string    `gorm:"column:effective_from;type:char(10);not null;uniqueIndex:lease_effective"`
	MonthlyRent   int       `gorm:"column:monthly_rent;type:bigint;not null"`
	PaymentMonths int       `gorm:"column:rent_payment_months;type:bigint;not null"`
	PaymentFrom   int       `gorm:"column:payment_from;type:bigint;not null"`
	ItemsJSON     string    `gorm:"column:items;type:json;not null"`
	ActorID       string    `gorm:"column:actor_id;type:varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;not null"`
	Reason        string    `gorm:"column:reason;type:varchar(255);not null"`
	CreatedAt     time.Time `gorm:"column:created_at;not null;autoCreateTime;<-:create"`
}

func (TenantTerm) TableName() string { return "tenant_terms" }

type BillItem struct {
	Waived          bool    `gorm:"column:waived;not null"`
	ID              int     `gorm:"column:id;type:bigint;primaryKey;autoIncrement"`
	TenantID        int     `gorm:"column:tenant_id;type:bigint;not null;uniqueIndex:lease_active_item"`
	BillID          int     `gorm:"column:bill_id;type:bigint;not null;index"`
	ActiveKey       *string `gorm:"column:active_key;type:varchar(160);uniqueIndex:lease_active_item"`
	SourceKey       string  `gorm:"column:source_key;type:varchar(160);not null"`
	Kind            string  `gorm:"column:kind;type:varchar(16);not null"`
	SnapshotJSON    string  `gorm:"column:snapshot;type:json;not null"`
	AdjustmentsJSON string  `gorm:"column:adjustments;type:json;not null"`
	Amount          int     `gorm:"column:amount;type:bigint;not null"`
	Settled         int     `gorm:"column:settled;type:bigint;not null"`
}

func (BillItem) TableName() string { return "bill_items" }

type Payment struct {
	ID          int                  `gorm:"column:id;type:bigint;primaryKey;autoIncrement"`
	TenantID    int                  `gorm:"column:tenant_id;type:bigint;not null;index"`
	RoomID      int                  `gorm:"column:room_id;type:bigint;not null;index"`
	Kind        string               `gorm:"column:kind;type:varchar(24);not null"`
	Amount      int                  `gorm:"column:amount;type:bigint;not null"`
	Channel     string               `gorm:"column:channel;type:varchar(16);not null"`
	OccurredAt  time.Time            `gorm:"column:occurred_at;not null;index"`
	CreatedAt   time.Time            `gorm:"column:created_at;not null;autoCreateTime;<-:create"`
	OriginalID  int                  `gorm:"column:original_id;type:bigint;not null;index"`
	ActorID     string               `gorm:"column:actor_id;type:varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;not null"`
	Reason      string               `gorm:"column:reason;type:varchar(255);not null"`
	Allocations []*PaymentAllocation `gorm:"foreignKey:PaymentID;references:ID"`
}

func (Payment) TableName() string { return "payments" }

type PaymentAllocation struct {
	ID        int `gorm:"column:id;type:bigint;primaryKey;autoIncrement"`
	PaymentID int `gorm:"column:payment_id;type:bigint;not null;index"`
	BillID    int `gorm:"column:bill_id;type:bigint;not null;index"`
	ItemID    int `gorm:"column:item_id;type:bigint;not null"`
	Amount    int `gorm:"column:amount;type:bigint;not null"`
}

func (PaymentAllocation) TableName() string { return "payment_allocations" }

type CheckoutSettlement struct {
	ID           int       `gorm:"column:id;type:bigint;primaryKey;autoIncrement"`
	TenantID     int       `gorm:"column:tenant_id;type:bigint;not null;uniqueIndex:lease_settlement"`
	Version      int       `gorm:"column:version;type:bigint;not null;uniqueIndex:lease_settlement"`
	SnapshotJSON string    `gorm:"column:snapshot;type:json;not null"`
	ActorID      string    `gorm:"column:actor_id;type:varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;not null"`
	CreatedAt    time.Time `gorm:"column:created_at;not null;autoCreateTime;<-:create"`
}

func (CheckoutSettlement) TableName() string { return "checkout_settlements" }

// BillingOperation prevents a retried request from writing a second set of transactions.
type BillingOperation struct {
	ID         int       `gorm:"column:id;type:bigint;primaryKey;autoIncrement"`
	ActorID    string    `gorm:"column:actor_id;type:varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;not null;uniqueIndex:billing_request"`
	Action     string    `gorm:"column:action;type:varchar(32);not null;uniqueIndex:billing_request"`
	RequestID  string    `gorm:"column:request_id;type:varchar(120) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;not null;uniqueIndex:billing_request"`
	Digest     string    `gorm:"column:digest;type:char(64);not null"`
	TenantID   int       `gorm:"column:tenant_id;type:bigint;not null;index"`
	ResultJSON string    `gorm:"column:result;type:json;not null"`
	CreatedAt  time.Time `gorm:"column:created_at;not null;autoCreateTime;<-:create"`
}

func (BillingOperation) TableName() string { return "billing_operations" }

type MeterReview struct {
	ID         int        `gorm:"column:id;type:bigint;primaryKey;autoIncrement"`
	TenantID   int        `gorm:"column:tenant_id;type:bigint;not null;index"`
	ActorID    string     `gorm:"column:actor_id;type:varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;not null"`
	PointsJSON string     `gorm:"column:points;type:json;not null"`
	CreatedAt  time.Time  `gorm:"column:created_at;not null;autoCreateTime;<-:create"`
	ResolvedAt *time.Time `gorm:"column:resolved_at"`
}

func (MeterReview) TableName() string { return "meter_reviews" }
