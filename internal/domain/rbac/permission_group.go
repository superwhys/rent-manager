package rbac

import (
	"strings"
	"time"
)

const builtinGroupPrefix = "rent.builtin."

func BuiltinGroupCode(permission string) string { return builtinGroupPrefix + permission }

func IsBuiltinGroup(code string) bool {
	return strings.HasPrefix(strings.ToLower(code), builtinGroupPrefix)
}

type PermissionGroup struct {
	ID              int
	Code            string
	Name            string
	Description     *string
	SortOrder       int
	IsActive        bool
	PermissionCodes []string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       *time.Time
}

func NewPermissionGroup(params CreatePermissionGroupParams) (*PermissionGroup, error) {
	description := strings.TrimSpace(params.Description)
	group := &PermissionGroup{
		Code:      strings.TrimSpace(params.Code),
		Name:      strings.TrimSpace(params.Name),
		SortOrder: params.SortOrder,
		IsActive:  true,
	}
	if description != "" {
		group.Description = &description
	}
	if err := group.Validate(); err != nil {
		return nil, err
	}
	return group, nil
}

func (g *PermissionGroup) Validate() error {
	if IsBuiltinGroup(g.Code) {
		return ErrBuiltinGroup
	}
	if g.Code == "" {
		return ErrPermissionGroupCodeRequired
	}
	if g.Name == "" {
		return ErrPermissionGroupNameRequired
	}
	return nil
}
