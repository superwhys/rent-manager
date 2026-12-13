package meteritem

import "context"

type Repository interface {
	Create(ctx context.Context, item *MeterItem) (*MeterItem, error)
	Get(ctx context.Context, accountID string, id int) (*MeterItem, error)
	List(ctx context.Context, query ListQuery) ([]*MeterItem, error)
	Delete(ctx context.Context, accountID string, id int) error
	Update(ctx context.Context, item *MeterItem) (*MeterItem, error)
}
