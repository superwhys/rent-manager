package rbac

import (
	"context"
	"errors"
)

var _ IRbacService = (*RbacService)(nil)

type IRbacService interface {
	RequireUnitPermission(
		ctx context.Context,
		accountID string,
		unitID int,
		permissionCode string,
	) error
}

type RbacService struct {
	repo Repository
}

func NewRbacService(repo Repository) *RbacService {
	return &RbacService{repo: repo}
}

// RequireBillCollection checks ordinary rent collection for a delegated account.
func RequireBillCollection(ctx context.Context, auth IRbacService, actor string, unitID int) error {
	if err := auth.RequireUnitPermission(ctx, actor, unitID, PermissionRentBillView); err != nil {
		return err
	}
	err := auth.RequireUnitPermission(ctx, actor, unitID, PermissionRentBillManage)
	if errors.Is(err, ErrForbidden) {
		return auth.RequireUnitPermission(ctx, actor, unitID, PermissionRentBillCollect)
	}
	return err
}

func (s *RbacService) RequireUnitPermission(
	ctx context.Context,
	accountID string,
	unitID int,
	permissionCode string,
) error {
	if permissionCode == "" {
		return ErrPermissionCodeEmpty
	}

	allowed, err := s.repo.HasUnitPermission(ctx, accountID, unitID, permissionCode)
	if err != nil {
		return err
	}

	if !allowed {
		return ErrForbidden
	}

	return nil
}
