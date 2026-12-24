package svc

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"roadoccupy.local/server/internal/config"
)

func testMapEditorService() *MapEditorService {
	return NewMapEditorService(&config.Config{MapEditor: config.MapEditor{
		BaseURL:   "http://115.159.67.12:8080",
		EntryPath: "/map-locator",
	}})
}

func TestMapEditorLaunchVOFromLoginResult(t *testing.T) {
	// 模拟编辑器 /api/user/auth/login 的真实响应（结构与字段名与线上一致）
	payload := `{
		"access_token":"header.payload.sig",
		"token_type":"Bearer",
		"expires_in":86400,
		"user":{
			"id":62,
			"user_id":"USER_20251119_0229",
			"username":"super_admin",
			"nickname":"super_admin",
			"gender":1,
			"email":"zha2313n@example.com",
			"phone":"13800138000",
			"avatar":"",
			"organization":"总公司",
			"created_at":"2025-11-19T15:24:11+08:00",
			"status":1,
			"last_login_time":"2026-12-23T08:47:01+08:00",
			"roles":[{
				"id":18,
				"role_id":"super_admin",
				"role_name":"超级管理员",
				"permissions":[{"id":3,"perm_id":"testperm123","perm_name":"超级管理"}]
			}]
		}
	}`

	var login editorLoginResult
	if err := json.Unmarshal([]byte(payload), &login); err != nil {
		t.Fatalf("解析登录响应失败：%v", err)
	}
	vo := testMapEditorService().buildLaunchVO(&login)

	if vo.Entry != "/map-editor/map-locator" {
		t.Fatalf("落地菜单应指向地图及定位管理，实际 %q", vo.Entry)
	}
	if vo.Token != "Bearer header.payload.sig" {
		t.Fatalf("token 前缀处理不正确：%q", vo.Token)
	}
	if vo.TokenExpiresAt <= 0 {
		t.Fatalf("tokenExpiresAt 应为未来毫秒时间戳：%d", vo.TokenExpiresAt)
	}
	if len(vo.Permissions) != 1 || vo.Permissions[0] != "testperm123" {
		t.Fatalf("权限展平结果不正确：%#v", vo.Permissions)
	}
	info := vo.UserInfo
	if info.UserID != "USER_20251119_0229" || info.UserName != "super_admin" {
		t.Fatalf("用户标识映射不正确：%#v", info)
	}
	if info.Gender != "1" || info.Status != 1 || info.Organization != "总公司" {
		t.Fatalf("用户资料映射不正确：%#v", info)
	}
	if info.Role.ID != 18 || info.Role.RoleName != "超级管理员" || info.Role.RoleID != "super_admin" {
		t.Fatalf("角色映射不正确：%#v", info.Role)
	}
	if info.OrgID != nil {
		t.Fatalf("示例令牌载荷不含 organization_id 时不应写入 orgId：%d", *info.OrgID)
	}
}

func TestMapEditorJWTOrgIDAndRoleNormalization(t *testing.T) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claims := base64.RawURLEncoding.EncodeToString([]byte(`{"user_id":"U1","organization_id":1,"exp":1798073221}`))
	token := header + "." + claims + ".sig"
	orgID := jwtOrganizationID(token)
	if orgID == nil || *orgID != 1 {
		t.Fatalf("应解析令牌载荷 organization_id=1，实际 %v", orgID)
	}

	cases := map[string]string{
		"super_admin":   "super_admin",
		"SuperAdmin":    "super_admin",
		"project_admin": "project_admin",
		"projectAdmin":  "project_admin",
		"DRIVER":        "driver",
		"warehouse":     "user",
		"":              "user",
	}
	for input, want := range cases {
		if got := editorRoleID(input); got != want {
			t.Fatalf("角色 %q 归一化应为 %q，实际 %q", input, want, got)
		}
	}
}

func TestMapEditorEntryPathNormalization(t *testing.T) {
	cases := map[string]string{
		"":                     "/map-editor/map-locator",
		"/map-locator":         "/map-editor/map-locator",
		"map-locator":          "/map-editor/map-locator",
		"/map-editor/overview": "/map-editor/overview",
	}
	for input, want := range cases {
		service := NewMapEditorService(&config.Config{MapEditor: config.MapEditor{EntryPath: input}})
		if got := service.entryPath(); got != want {
			t.Fatalf("EntryPath %q 应为 %q，实际 %q", input, want, got)
		}
	}
}

func TestMapEditorMissingConfig(t *testing.T) {
	service := NewMapEditorService(&config.Config{})
	if _, err := service.Launch(t.Context()); err == nil {
		t.Fatal("未配置编辑器地址或账号时应返回错误")
	}
}
