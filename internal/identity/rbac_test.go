package identity

import "testing"

func TestRolePermissionMatrix(t *testing.T) {
	allowed := map[string][]string{
		RoleUser:            {"usage:read", "apikey:write", "billing:read", "analysis:read", "alert:write", "member:read", "settings:read", "settings:write"},
		RoleOpsSuperAdmin:   {"operations:read", "operations:model:write", "operations:user:manage", "operations:finance:approve"},
		RoleOpsAdmin:        {"operations:read", "operations:model:write", "operations:release:write", "operations:user:status"},
		RoleOpsFinanceAdmin: {"operations:read", "operations:price:approve", "operations:finance:write"},
	}
	for role, permissions := range allowed {
		for _, permission := range permissions {
			if !HasPermission(role, permission) {
				t.Fatalf("expected %s to have %s", role, permission)
			}
		}
	}
}

func TestRolePermissionMatrixDenies(t *testing.T) {
	denied := [][2]string{
		{RoleUser, "member:write"},
		{RoleUser, "finance:read"},
		{RoleUser, "audit:read"},
		{RoleUser, "usage:team"},
		{RoleOpsAdmin, "operations:user:manage"},
		{RoleOpsFinanceAdmin, "operations:model:write"},
		{RoleUser, "operations:read"},
	}
	for _, test := range denied {
		if HasPermission(test[0], test[1]) {
			t.Fatalf("expected %s not to have %s", test[0], test[1])
		}
	}
}

func TestFeatureMenus(t *testing.T) {
	userMenus := Menus(RoleUser)
	expected := []string{
		"/console/overview",
		"/console/api-usage", "/console/coding-plans", "/console/coding-my-plan",
		"/console/token-plans", "/console/token-usage", "/console/docs",
	}
	for _, path := range expected {
		if !containsMenu(userMenus, path) {
			t.Fatalf("expected user menu %s", path)
		}
	}
	if containsMenu(userMenus, "/console/settings") {
		t.Fatal("user must not see settings without organization context")
	}
}

func containsMenu(menus []Menu, path string) bool {
	for _, menu := range menus {
		if menu.Path == path {
			return true
		}
	}
	return false
}

func TestMenusFollowRole(t *testing.T) {
	for _, role := range []string{RoleUser, RoleOpsSuperAdmin, RoleOpsAdmin, RoleOpsFinanceAdmin} {
		if len(Menus(role)) == 0 {
			t.Fatalf("expected menus for %s", role)
		}
	}
}

func TestOpsPlanMenusAreSplitByProduct(t *testing.T) {
	for _, role := range []string{RoleOpsSuperAdmin, RoleOpsAdmin, RoleOpsFinanceAdmin} {
		menus := Menus(role)
		if !containsMenu(menus, "/ops/coding-plans") || !containsMenu(menus, "/ops/token-plans") {
			t.Fatalf("expected %s to see split Coding Plan and Token Plan menus", role)
		}
		if containsMenu(menus, "/ops/plans") {
			t.Fatalf("expected %s not to see the old combined plan menu", role)
		}
	}
}

func TestOpsMenusStayInsideOpsWorkspace(t *testing.T) {
	for _, role := range []string{RoleOpsSuperAdmin, RoleOpsAdmin, RoleOpsFinanceAdmin} {
		for _, menu := range Menus(role) {
			if len(menu.Path) < 4 || menu.Path[:4] != "/ops" {
				t.Fatalf("expected %s menu %s to stay in /ops", role, menu.Path)
			}
		}
	}
}
