package rentbill

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/superwhys/rent-manager/internal/domain/meterreading"
)

type Scope struct {
	WithHandover bool
	Owner        string
	UnitID       int
	TenantID     int
	RoomID       int
}

type Mutation struct {
	Scope
	ActorID   string
	Action    string
	RequestID string
	Digest    string
}

func Digest(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (op Mutation) Validate() error {
	if op.Owner == "" || op.UnitID <= 0 || op.RoomID <= 0 || op.TenantID <= 0 {
		return ErrOperation
	}
	if op.ActorID == "" || op.Action == "" || op.Digest == "" ||
		len(op.RequestID) > 120 || strings.TrimSpace(op.RequestID) == "" {
		return ErrOperation
	}
	return nil
}

type Result struct {
	TenantID          int   `json:"tenant_id"`
	BillIDs           []int `json:"bill_ids"`
	PaymentIDs        []int `json:"payment_ids"`
	PointIDs          []int `json:"point_ids"`
	SettlementVersion int   `json:"settlement_version,omitempty"`
}

type BookRepository interface {
	List(ctx context.Context, scope Scope) ([]*Book, error)
	Change(ctx context.Context, op Mutation, apply func(*Book) error) (Result, error)
	PaymentRoom(ctx context.Context, paymentID int) (roomID, tenantID int, err error)
}

type SettlementLine struct {
	BillID  int    `json:"bill_id"`
	Label   string `json:"label"`
	Start   string `json:"start_date"`
	End     string `json:"end_date"`
	Amount  int    `json:"amount"`
	Settled int    `json:"settled"`
}

type Settlement struct {
	RoomNo          string           `json:"room_no"`
	Lines           []SettlementLine `json:"lines"`
	MissingItems    []string         `json:"missing_items"`
	Received        int              `json:"received"`
	RentRefund      int              `json:"rent_refund"`
	DepositRefund   int              `json:"deposit_refund"`
	Transferred     int              `json:"transferred"`
	DepositBefore   int              `json:"deposit_before"`
	Deducted        int              `json:"deducted"`
	Offset          int              `json:"offset"`
	DeductionReason string           `json:"deduction_reason"`
	Version         int              `json:"version"`
	Date            string           `json:"checkout_date"`
	LastRentDate    string           `json:"last_rent_date"`
	ActorID         string           `json:"actor_id"`
	At              time.Time        `json:"created_at"`
	Reason          string           `json:"reason"`
	FollowUp        string           `json:"follow_up_date"`
	Deferred        bool             `json:"deferred"`
	Missing         int              `json:"missing_count"`
	Outstanding     int              `json:"outstanding"`
	Credit          int              `json:"credit"`
	DepositBalance  int              `json:"deposit_balance"`
	BillIDs         []int            `json:"bill_ids"`
	PaymentIDs      []int            `json:"payment_ids"`
}

func (b *Book) Revision() string {
	// Only include persisted versions and identities. Queries must load them in ID order.
	data := struct {
		Reviews           []int
		TenantID, Version int
		RoomNo            string
		PointVersions     [][2]int
		BillVersions      [][2]int
		PaymentIDs        []int
		Settlements       int
	}{TenantID: b.Lease.ID, Version: b.Lease.Version, RoomNo: b.Lease.RoomNo, Settlements: len(b.Settlements)}
	for _, p := range b.Points {
		data.PointVersions = append(data.PointVersions, [2]int{p.ID, p.Version})
	}
	for _, v := range b.Bills {
		data.BillVersions = append(data.BillVersions, [2]int{v.ID, v.Version})
	}
	for _, v := range b.Payments {
		data.PaymentIDs = append(data.PaymentIDs, v.ID)
	}
	for _, review := range b.Reviews {
		data.Reviews = append(data.Reviews, review.ID)
	}
	return Digest(data)
}

func (b *Book) AddPoints(points []meterreading.Point) {
	b.Points = append(b.Points, points...)
}
