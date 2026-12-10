package svc

import (
	"testing"

	"roadoccupy.local/server/internal/core"
)

// 列表归属策略：只对劳务分包人员收口到本人，项目管理人员暂不过滤。
// 管理端页面即使误传 scope=MINE 也仍然看全部，避免审批人只看到自己建的单。
func TestResolveListOwner(t *testing.T) {
	labor := &core.Principal{ID: 7, Role: core.RoleLabor}
	manager := &core.Principal{ID: 2, Role: core.RoleManager}

	cases := []struct {
		name      string
		user      *core.Principal
		scope     string
		wantOwner int64
		wantNil   bool
		wantCode  core.ErrorCode
	}{
		{name: "劳务-不传scope-默认本人", user: labor, scope: "", wantOwner: 7},
		{name: "劳务-MINE-本人", user: labor, scope: "MINE", wantOwner: 7},
		{name: "劳务-mine-小写也生效", user: labor, scope: " mine ", wantOwner: 7},
		{name: "劳务-ALL-越权", user: labor, scope: "ALL", wantCode: core.CodeForbidden},
		{name: "劳务-非法scope", user: labor, scope: "FRIENDS", wantCode: core.CodeInvalidParam},
		{name: "管理员-不传scope-全部", user: manager, scope: "", wantNil: true},
		{name: "管理员-ALL-全部", user: manager, scope: "ALL", wantNil: true},
		{name: "管理员-MINE-不过滤", user: manager, scope: "MINE", wantNil: true},
		{name: "管理员-非法scope", user: manager, scope: "FRIENDS", wantCode: core.CodeInvalidParam},
		{name: "未登录", user: nil, scope: "MINE", wantCode: core.CodeUnauthorized},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			owner, err := resolveListOwner(tc.user, tc.scope)
			if tc.wantCode != (core.ErrorCode{}) {
				apiErr, ok := err.(*core.ApiError)
				if !ok || apiErr.Code != tc.wantCode {
					t.Fatalf("期望错误码 %v，实际 %v", tc.wantCode, err)
				}
				if owner != nil {
					t.Fatalf("出错时不应返回 owner，实际 %v", *owner)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错：%v", err)
			}
			if tc.wantNil {
				if owner != nil {
					t.Fatalf("期望不过滤，实际 owner=%d", *owner)
				}
				return
			}
			if owner == nil || *owner != tc.wantOwner {
				t.Fatalf("期望 owner=%d，实际 %v", tc.wantOwner, owner)
			}
		})
	}
}

// 详情/冲突读取的归属规则与列表同口径：只对劳务收口，管理员不限制。
func TestCanAccessApplication(t *testing.T) {
	labor := &core.Principal{ID: 1, Role: core.RoleLabor}
	otherLabor := &core.Principal{ID: 2, Role: core.RoleLabor}
	manager := &core.Principal{ID: 3, Role: core.RoleManager}

	if !canAccessApplication(labor, 1) {
		t.Fatal("劳务打开自己的单据应放行")
	}
	if canAccessApplication(otherLabor, 1) {
		t.Fatal("劳务打开他人单据应被拒")
	}
	if !canAccessApplication(manager, 1) {
		t.Fatal("管理员打开他人单据应放行（列表能看到就要能点进去）")
	}
	if !canAccessApplication(manager, 3) {
		t.Fatal("管理员打开自己的单据应放行")
	}
}
