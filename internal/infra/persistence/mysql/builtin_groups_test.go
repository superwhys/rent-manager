package mysql

import (
	"errors"
	"slices"
	"testing"

	appcore "github.com/superwhys/rent-manager/internal/app"
	apprbac "github.com/superwhys/rent-manager/internal/app/rbac"
	domainrbac "github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
)

func TestBuiltinGroupsAndRoleReplacement(t *testing.T) {
	db := newTestDB(t)
	owner, target, unit := seedRBACUnit(t, db)
	ctx := appcore.SetAccountIDToContext(t.Context(), owner)
	for range 2 {
		if err := EnsureBuiltinGroups(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewRBACRepository(db)
	groups, err := repo.ListPermissionGroups(ctx)
	if err != nil || len(groups) != len(domainrbac.BuiltinPermissions()) {
		t.Fatalf("groups=%d, %v", len(groups), err)
	}
	ids := map[string]int{}
	for _, group := range groups {
		if len(group.PermissionCodes) != 1 || !group.IsActive ||
			!domainrbac.IsBuiltinPermission(group.PermissionCodes[0]) {
			t.Fatalf("unexpected group = %+v", group)
		}
		ids[group.PermissionCodes[0]] = group.ID
	}
	view := ids[domainrbac.PermissionTenantView]
	manage := ids[domainrbac.PermissionTenantManage]
	if err := repo.AddPermissionsToPermissionGroup(
		ctx,
		view,
		[]string{domainrbac.PermissionTenantManage},
	); !errors.Is(
		err,
		domainrbac.ErrBuiltinGroup,
	) {
		t.Fatal(err)
	}
	if err := repo.RemovePermissionsFromPermissionGroup(
		ctx,
		view,
		[]string{domainrbac.PermissionTenantView},
	); !errors.Is(
		err,
		domainrbac.ErrBuiltinGroup,
	) {
		t.Fatal(err)
	}
	svc := apprbac.NewService(repo, nil, nil, nil)
	create := func(name string, groupIDs ...int) ([]*domainrbac.Role, error) {
		return svc.CreateRoles(
			ctx,
			&apprbac.CreateRolesCommand{
				Roles: []apprbac.CreateRoleItem{{Name: name, PermissionGroupIDs: groupIDs}},
			},
		)
	}
	if _, err := create(
		"出租管理",
		view,
		99999,
	); !errors.Is(
		err,
		domainrbac.ErrPermissionGroupNotFound,
	) {
		t.Fatal(err)
	}
	roles, err := create("出租管理", view, view)
	if err != nil || len(roles) != 1 || !slices.Equal(roles[0].PermissionGroupIDs, []int{view}) {
		t.Fatalf("role = %+v, %v", roles, err)
	}
	roleID := roles[0].ID
	params := domainrbac.UnitAccountRolesParams{
		UnitID:          unit.ID,
		OwnerAccountID:  owner,
		TargetAccountID: target,
		RoleIDs:         []int{roleID},
	}
	if _, err := repo.GrantUnitRoles(ctx, params); err != nil {
		t.Fatal(err)
	}
	assertCodes := func(want ...string) {
		t.Helper()
		access, err := svc.GetAccess(appcore.SetAccountIDToContext(ctx, target))
		if err != nil || access.IsAdmin || !slices.Equal(access.Grants[unit.ID], want) {
			t.Fatalf("access=%+v, %v, want=%v", access, err, want)
		}
		for _, code := range []string{domainrbac.PermissionTenantView, domainrbac.PermissionTenantManage} {
			ok, err := repo.HasUnitPermission(ctx, target, unit.ID, code)
			if err != nil || ok != slices.Contains(want, code) {
				t.Fatalf("%s=%v, %v", code, ok, err)
			}
		}
	}
	assertCodes(domainrbac.PermissionTenantView)
	update := &apprbac.UpdateRoleCommand{RoleID: roleID, Name: "改名"}
	if _, err := svc.UpdateRole(ctx, update); err != nil {
		t.Fatal(err)
	}
	assertCodes(domainrbac.PermissionTenantView)
	update.Name = "事务回滚"
	update.PermissionGroupIDs = []int{99999}
	if _, err := svc.UpdateRole(
		ctx,
		update,
	); !errors.Is(
		err,
		domainrbac.ErrPermissionGroupNotFound,
	) {
		t.Fatal(err)
	}
	role, err := svc.GetRole(ctx, roleID)
	if err != nil || role.Name != "改名" {
		t.Fatalf("invalid update leaked: %+v, %v", role, err)
	}
	assertCodes(domainrbac.PermissionTenantView)
	update.Name = "租客管家"
	update.PermissionGroupIDs = []int{view, manage}
	if _, err := svc.UpdateRole(ctx, update); err != nil {
		t.Fatal(err)
	}
	assertCodes(domainrbac.PermissionTenantManage, domainrbac.PermissionTenantView)
	update.PermissionGroupIDs = []int{}
	if _, err := svc.UpdateRole(ctx, update); err != nil {
		t.Fatal(err)
	}
	assertCodes()
	update.PermissionGroupIDs = []int{view}
	if _, err := svc.UpdateRole(ctx, update); err != nil {
		t.Fatal(err)
	}
	if err := repo.RevokeUnitRoles(ctx, params); err != nil {
		t.Fatal(err)
	}
	assertCodes()
}

func TestBuiltinGroupsNeverBroadenExistingGroups(t *testing.T) {
	db := newTestDB(t)
	group := &models.PermissionGroup{
		Code: domainrbac.BuiltinGroupCode(domainrbac.PermissionUnitView),
		Name: "原有权限组",
	}
	if err := db.Create(group).Error; err != nil {
		t.Fatal(err)
	}
	if err := EnsureBuiltinGroups(
		t.Context(),
		db,
	); !errors.Is(
		err,
		domainrbac.ErrBuiltinGroupConflict,
	) {
		t.Fatal(err)
	}
	groups, err := NewRBACRepository(db).ListPermissionGroups(t.Context())
	if err != nil || len(groups) != 1 || len(groups[0].PermissionCodes) != 0 {
		t.Fatalf("existing bindings changed: %+v, %v", groups, err)
	}
}
