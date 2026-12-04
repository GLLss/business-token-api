package identity

import "testing"

func TestRolePermissionMatrix(t *testing.T) {
	allowed := map[string][]string{
		RoleAdmin: {"apikey:write", "member:write", "project:write", "finance:read", "analysis:read", "alert:write", "audit:read", "settings:write"},
		RoleUser:  {"usage:read", "apikey:write", "billing:read", "analysis:read", "alert:write"},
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
		{RoleUser, "settings:write"},
		{RoleUser, "usage:team"},
	}
	for _, test := range denied {
		if HasPermission(test[0], test[1]) {
			t.Fatalf("expected %s not to have %s", test[0], test[1])
		}
	}
}

func TestFeatureMenus(t *testing.T) {
	adminMenus := Menus(RoleAdmin)
	expected := []string{
		"/console/finance-center", "/console/analysis", "/console/model-prices",
		"/console/alerts", "/console/audit-logs", "/console/settings",
	}
	for _, path := range expected {
		if !containsMenu(adminMenus, path) {
			t.Fatalf("expected admin menu %s", path)
		}
	}
	if containsMenu(Menus(RoleUser), "/console/finance-center") {
		t.Fatal("user must not see finance center")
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
	for _, role := range []string{RoleAdmin, RoleUser} {
		if len(Menus(role)) == 0 {
			t.Fatalf("expected menus for %s", role)
		}
	}
}
