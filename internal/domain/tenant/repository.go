package tenant

import (
	"context"
	"time"
)

// Handover is a closing reading of the immediately preceding occupancy.
type Handover struct {
	ID       int       `json:"id"`
	TenantID int       `json:"tenant_id"`
	ItemID   int       `json:"meter_item_id"`
	Date     string    `json:"checkout_date"`
	Value    float64   `json:"current_reading"`
	At       time.Time `json:"reading_time"`
}

// SaveOptions binds a lease change to its preview and the state read by it.
type SaveOptions struct {
	Action           string
	ActorID          string
	RequestID        string
	Digest           string
	Revision         string
	CheckFees        bool
	FirstTotal       int
	CollectOnCheckIn bool
	PaymentRemark    string
}

type Repository interface {
	Previous(ctx context.Context, accountID string, lease *Tenant) ([]Handover, error)
	Completed(ctx context.Context, op SaveOptions) (int, error)
	CountExpiring(ctx context.Context, accountID string, unitID int, until string) (int, error)
	Get(ctx context.Context, accountID string, unitID, id int) (*Tenant, error)
	List(ctx context.Context, accountID string, unitID int) ([]*Tenant, error)
	Save(ctx context.Context, accountID string, tenant *Tenant, op SaveOptions) (*Tenant, error)
}
