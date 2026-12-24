package svc

import (
	"strings"
	"testing"

	"roadoccupy.local/server/internal/core"
)

func TestValidateRolePermissionConsistencyForLaborOverview(t *testing.T) {
	labor := &core.RoleVO{Code: "LABOR", BaseRole: "LABOR"}
	if err := validateRolePermissionConsistency(labor, []string{"application.view", "map.live"}); err == nil {
		t.Fatal("劳务分包角色缺少 map.overview 时应校验失败")
	} else if !strings.Contains(err.Error(), "map.overview") || !strings.Contains(err.Error(), "占道总图") {
		t.Fatalf("校验提示应明确占道总图权限，实际：%v", err)
	}
	if err := validateRolePermissionConsistency(labor, []string{"map.overview", "application.view"}); err != nil {
		t.Fatalf("劳务分包角色包含 map.overview 时应通过：%v", err)
	}

	customLabor := &core.RoleVO{Code: "CUSTOM_LABOR", BaseRole: "LABOR"}
	if err := validateRolePermissionConsistency(customLabor, []string{"application.view"}); err == nil {
		t.Fatal("以 LABOR 为基础角色的自定义角色同样需保留 map.overview")
	}

	// 其他角色保持原配置流程，不做强制校验
	area := &core.RoleVO{Code: "AREA_MANAGER", BaseRole: "AREA_MANAGER"}
	if err := validateRolePermissionConsistency(area, []string{"application.view"}); err != nil {
		t.Fatalf("片区经理角色配置不应受影响：%v", err)
	}
	manager := &core.RoleVO{Code: "MANAGER", BaseRole: "MANAGER"}
	if err := validateRolePermissionConsistency(manager, nil); err != nil {
		t.Fatalf("场保部管理员角色配置不应受影响：%v", err)
	}
}

func TestWithRequiredRolePermissionsForLaborCreate(t *testing.T) {
	got := withRequiredRolePermissions("LABOR", []string{"application.view", "map.live"})
	if len(got) != 3 || got[2] != "map.overview" {
		t.Fatalf("以 LABOR 为基础角色新建时应自动补齐 map.overview，实际：%v", got)
	}
	dup := withRequiredRolePermissions("LABOR", []string{"map.overview", "application.view"})
	if len(dup) != 2 {
		t.Fatalf("已包含 map.overview 时不应重复追加，实际：%v", dup)
	}
	other := withRequiredRolePermissions("MANAGER", []string{"application.view"})
	if len(other) != 1 || other[0] != "application.view" {
		t.Fatalf("其他基础角色新建时不应改动权限，实际：%v", other)
	}
}
