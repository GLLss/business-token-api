package identity

const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

var rolePermissions = map[string]map[string]bool{
	RoleAdmin: allPermissions(),
	RoleUser: permissionSet(
		"usage:read", "apikey:read", "apikey:write", "billing:read", "analysis:read", "alert:read", "alert:write",
	),
}

var roleMenus = map[string][]Menu{
	RoleAdmin: adminMenus(),
	RoleUser: {
		{Title: "我的用量", Path: "/console/overview"},
		{Title: "深度分析", Path: "/console/analysis"},
		{Title: "额度与套餐", Path: "/console/plans"},
		{Title: "请求明细", Path: "/console/request-logs"},
		{Title: "API Key", Path: "/console/api-keys"},
		{Title: "模型与价格", Path: "/console/model-prices"},
		{Title: "告警中心", Path: "/console/alerts"},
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

func allPermissions() map[string]bool {
	return permissionSet(
		"usage:read", "usage:team", "apikey:read", "apikey:write", "member:read", "member:write",
		"project:read", "project:write", "finance:read", "billing:read", "analysis:read",
		"alert:read", "alert:write", "audit:read", "settings:read", "settings:write",
	)
}

func adminMenus() []Menu {
	return []Menu{
		{Title: "团队用量", Path: "/console/overview"},
		{Title: "深度分析", Path: "/console/analysis"},
		{Title: "额度与套餐", Path: "/console/plans"},
		{Title: "请求明细", Path: "/console/request-logs"},
		{Title: "系统健康", Path: "/console/system-health"},
		{Title: "API Key", Path: "/console/api-keys"},
		{Title: "财务总览", Path: "/console/finance"},
		{Title: "财务中心", Path: "/console/finance-center"},
		{Title: "模型与价格", Path: "/console/model-prices"},
		{Title: "告警中心", Path: "/console/alerts"},
		{Title: "审计日志", Path: "/console/audit-logs"},
		{Title: "组织设置", Path: "/console/settings"},
	}
}
