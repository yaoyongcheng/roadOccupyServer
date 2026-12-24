package svc

import (
	"strings"

	"roadoccupy.local/server/internal/core"
)

/*
管理台角色权限与移动端可见性联动规则

移动端占道总图（/map）已对劳务分包（含通用分包）开放只读查看，
路由可见性由账号的「基础角色」决定（LABOR / AREA_MANAGER / MANAGER），
不读取管理台权限码。为保持管理台授权结果与移动端可见性一致：

  - 权限目录沿用既有 map.overview（查看占道总图），不新增权限码；
  - 劳务分包角色（内置 LABOR 及以 LABOR 为基础角色的自定义角色）
    必须保留 map.overview，保存角色权限时校验；
  - 以劳务分包为基础角色新建角色时自动补齐 map.overview；
  - 其他角色（片区经理 / 场保部管理员）的权限配置与校验流程保持不变。
*/

// permissionMapOverview 占道总图查看权限码（沿用 sys_permission 既有命名口径）。
const permissionMapOverview = "map.overview"

// laborOverviewPermissionError 劳务分包角色缺少占道总图查看权限时的提示。
const laborOverviewPermissionError = "劳务分包（含通用分包）在移动端可只读查看占道总图，角色权限需保留「查看占道总图（map.overview）」"

// requiresLaborOverviewPermission 判断角色是否必须保留占道总图只读查看权限：
// 内置劳务分包角色以及以 LABOR 为基础角色的自定义角色，在移动端均以劳务分包身份登录。
func requiresLaborOverviewPermission(role *core.RoleVO) bool {
	if role == nil {
		return false
	}
	return isLaborCode(role.Code) || isLaborCode(role.BaseRole)
}

func isLaborCode(value string) bool {
	return strings.EqualFold(strings.TrimSpace(value), string(core.RoleLabor))
}

// validateRolePermissionConsistency 保存角色权限前的联动校验：
// 仅约束劳务分包口径的角色保留 map.overview，其他角色原样放行。
func validateRolePermissionConsistency(role *core.RoleVO, codes []string) error {
	if !requiresLaborOverviewPermission(role) {
		return nil
	}
	for _, code := range codes {
		if strings.TrimSpace(code) == permissionMapOverview {
			return nil
		}
	}
	return core.Invalid(laborOverviewPermissionError)
}

// withRequiredRolePermissions 新建角色时补齐移动端固定可见权限：
// 以劳务分包为基础角色时自动带上 map.overview（已包含则不重复追加），其他基础角色原样返回。
func withRequiredRolePermissions(baseRole string, codes []string) []string {
	if !isLaborCode(baseRole) {
		return codes
	}
	for _, code := range codes {
		if strings.TrimSpace(code) == permissionMapOverview {
			return codes
		}
	}
	out := make([]string, 0, len(codes)+1)
	out = append(out, codes...)
	out = append(out, permissionMapOverview)
	return out
}
