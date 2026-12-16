package identity

const (
	RoleUser            = "user"
	RoleOpsSuperAdmin   = "ops_super_admin"
	RoleOpsAdmin        = "ops_admin"
	RoleOpsFinanceAdmin = "ops_finance_admin"
)

var rolePermissions = map[string]map[string]bool{
	RoleUser: permissionSet(
		"usage:read", "apikey:read", "apikey:write", "billing:read", "analysis:read", "alert:read", "alert:write",
		"member:read", "settings:read", "settings:write",
	),
	RoleOpsSuperAdmin: allOperationsPermissions(),
	RoleOpsAdmin: permissionSet(
		"operations:read", "operations:customer:write", "operations:price:read",
		"operations:price:submit", "operations:price:approve", "operations:price:publish", "operations:release:read", "operations:release:write",
		"operations:release:approve", "operations:model:read", "operations:model:write",
		"operations:risk:write", "operations:audit:read", "operations:user:read",
		"operations:user:status", "member:read",
	),
	RoleOpsFinanceAdmin: permissionSet(
		"operations:read", "operations:price:read", "operations:price:approve",
		"operations:price:publish", "operations:finance:read", "operations:finance:write",
		"operations:finance:approve", "operations:audit:read",
	),
}

var roleMenus = map[string][]Menu{
	RoleUser: {
		{Title: "用户控制台", Path: "/console/overview"},
		{Title: "用量统计", Path: "/console/api-usage"},
		{Title: "套餐管理", Path: "/console/coding-plans"},
		{Title: "我的套餐", Path: "/console/coding-my-plan"},
		{Title: "用量统计", Path: "/console/coding-usage"},
		{Title: "套餐管理", Path: "/console/token-plans"},
		{Title: "我的套餐", Path: "/console/token-my-plan"},
		{Title: "用量统计", Path: "/console/token-usage"},
		{Title: "席位分配", Path: "/console/coding-seats"},
		{Title: "席位分配", Path: "/console/token-seats"},
		{Title: "开发文档", Path: "/console/docs"},
	},
	RoleOpsSuperAdmin: opsMenus(true),
	RoleOpsAdmin:      opsMenus(true),
	RoleOpsFinanceAdmin: {
		{Title: "运营概览", Path: "/ops/overview"},
		{Title: "客户管理", Path: "/ops/organizations"},
		{Title: "客户订阅", Path: "/ops/customer-subscriptions"},
		{Title: "审计日志", Path: "/ops/audit"},
		{Title: "倍率管理", Path: "/ops/ratios"},
		{Title: "Coding Plan", Path: "/ops/coding-plans"},
		{Title: "Token Plan", Path: "/ops/token-plans"},
		{Title: "财务与对账", Path: "/ops/finance"},
	},
}

type Menu struct {
	Title string `json:"title"`
	Path  string `json:"path"`
}

func HasPermission(role, permission string) bool {
	return rolePermissions[role][permission]
}

func Menus(role string) []Menu {
	return roleMenus[role]
}

func permissionSet(permissions ...string) map[string]bool {
	result := make(map[string]bool, len(permissions))
	for _, permission := range permissions {
		result[permission] = true
	}
	return result
}

func allOperationsPermissions() map[string]bool {
	return permissionSet(
		"operations:read", "operations:manage", "operations:customer:write",
		"operations:price:read", "operations:price:submit", "operations:price:approve",
		"operations:price:publish", "operations:release:read", "operations:release:write",
		"operations:release:approve", "operations:model:read", "operations:model:write",
		"operations:finance:read", "operations:finance:write", "operations:finance:approve",
		"operations:risk:write", "operations:audit:read", "operations:user:read",
		"operations:user:status", "operations:user:manage",
	)
}

func opsMenus(includeUsers bool) []Menu {
	menus := []Menu{
		{Title: "运营概览", Path: "/ops/overview"},
		{Title: "客户管理", Path: "/ops/organizations"},
		{Title: "客户订阅", Path: "/ops/customer-subscriptions"},
	}
	if includeUsers {
		menus = append(menus, Menu{Title: "用户管理", Path: "/ops/users"})
	}
	menus = append(menus,
		Menu{Title: "模型管理", Path: "/ops/models"},
		Menu{Title: "系统用户", Path: "/ops/system-users"},
		Menu{Title: "审计日志", Path: "/ops/audit"},
		Menu{Title: "倍率管理", Path: "/ops/ratios"},
		Menu{Title: "Coding Plan", Path: "/ops/coding-plans"},
		Menu{Title: "Token Plan", Path: "/ops/token-plans"},
		Menu{Title: "财务与对账", Path: "/ops/finance"},
	)
	return menus
}
