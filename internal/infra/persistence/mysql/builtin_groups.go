package mysql

import (
	"context"
	"errors"

	"gorm.io/gorm"

	domainrbac "github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

// EnsureBuiltinGroups 为每个固定权限提供一组不可修改的绑定。已有同名组只校验，不增补权限。
func EnsureBuiltinGroups(ctx context.Context, db *gorm.DB) error {
	return query.Use(db.WithContext(ctx)).Transaction(func(tx *query.Query) error {
		g := tx.PermissionGroup
		for i, permission := range domainrbac.BuiltinPermissions() {
			code := domainrbac.BuiltinGroupCode(permission.Code)
			existing, err := g.WithContext(ctx).
				Where(g.Code.Eq(code)).
				Preload(g.PermissionBindings).
				Take()
			if err == nil {
				if existing.Code != code || existing.DeletedAt != nil || !*existing.IsActive ||
					len(existing.PermissionBindings) != 1 ||
					existing.PermissionBindings[0].PermissionCode != permission.Code {
					return domainrbac.ErrBuiltinGroupConflict
				}
				continue
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			group := &models.PermissionGroup{Code: code, Name: permission.Description, SortOrder: i}
			if err := g.WithContext(ctx).Create(group); err != nil {
				return err
			}
			if err := tx.PermissionGroupPermission.WithContext(ctx).
				Create(&models.PermissionGroupPermission{
					PermissionGroupID: group.ID, PermissionCode: permission.Code,
				}); err != nil {
				return err
			}
		}
		return nil
	})
}
