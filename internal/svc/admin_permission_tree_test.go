package svc

import (
	"testing"

	"roadoccupy.local/server/internal/core"
)

var testPermissionCatalog = []core.PermissionVO{
	{Code: "account.view", Module: "account", ModuleName: "账号管理", Name: "查看账号", Description: "查看账号列表与账号资料。", SortNo: 1},
	{Code: "account.manage", Module: "account", ModuleName: "账号管理", Name: "维护账号", Description: "新增、编辑、启用 / 停用、删除账号。", SortNo: 2},
	{Code: "permission.view", Module: "permission", ModuleName: "权限管理", Name: "查看权限配置", Description: "查看角色与权限配置、账号授权情况。", SortNo: 3},
	{Code: "permission.manage", Module: "permission", ModuleName: "权限管理", Name: "维护权限配置", Description: "调整角色权限、配置账号额外授权。", SortNo: 4},
	{Code: "map.view", Module: "map", ModuleName: "地图管理", Name: "查看地图版本", Description: "查看地图版本列表与地图更新状态。", SortNo: 5},
	{Code: "map.sync", Module: "map", ModuleName: "地图管理", Name: "更新地图数据", Description: "从源系统同步最新地图版本。", SortNo: 6},
	{Code: "map.live", Module: "map", ModuleName: "地图管理", Name: "查看实时地图", Description: "查看当前时刻正在占道的点位。", SortNo: 7},
	{Code: "map.overview", Module: "map", ModuleName: "地图管理", Name: "查看占道总图", Description: "查看指定日期的占道总图与审批汇总。", SortNo: 8},
	{Code: "flow.view", Module: "flow", ModuleName: "流程节点", Name: "查看流程节点", Description: "查看申请流程节点配置与顺序。", SortNo: 9},
	{Code: "flow.manage", Module: "flow", ModuleName: "流程节点", Name: "维护流程节点", Description: "新增、编辑、启停、排序、删除扩展流程节点。", SortNo: 10},
	{Code: "application.view", Module: "business", ModuleName: "审批业务", Name: "查看占道申请", Description: "查看占道申请列表与详情。", SortNo: 11},
	{Code: "application.create", Module: "business", ModuleName: "审批业务", Name: "提交占道申请", Description: "新建、修改并提交占道申请。", SortNo: 12},
	{Code: "application.approve", Module: "business", ModuleName: "审批业务", Name: "审批占道申请", Description: "通过或驳回占道申请、批量终审。", SortNo: 13},
	{Code: "complaint.handle", Module: "business", ModuleName: "审批业务", Name: "处理现场投诉", Description: "回复现场投诉并留痕。", SortNo: 14},
	{Code: "district.view", Module: "district", ModuleName: "划片区管理", Name: "查看道路片区", Description: "查看道路片区、片区道路范围与账号绑定关系。", SortNo: 15},
	{Code: "district.manage", Module: "district", ModuleName: "划片区管理", Name: "维护道路片区", Description: "创建、编辑、删除道路片区，调整片区道路范围与账号绑定。", SortNo: 16},
}

func collectPermissionTreeLeaves(nodes []core.PermissionNodeVO, scope string, out map[string]string, order *[]string) {
	for _, node := range nodes {
		if node.Scope != scope {
			continue
		}
		if node.NodeType == core.PermissionNodePermission {
			if node.PermissionCode == "" {
				continue
			}
			if _, exists := out[node.PermissionCode]; !exists {
				*order = append(*order, node.PermissionCode)
			}
			out[node.PermissionCode] = node.Key
			continue
		}
		collectPermissionTreeLeaves(node.Children, scope, out, order)
	}
}

// 目录树按移动端 / 管理端划分，16 个权限码各出现一次且层级符合端 → 模块 → 页面 → 权限项。
func TestBuildPermissionTreeSplitByScope(t *testing.T) {
	tree := buildPermissionTree(testPermissionCatalog)
	if len(tree) != 2 {
		t.Fatalf("期望 2 个端根节点，实际 %d", len(tree))
	}
	if tree[0].Key != core.PermissionScopeMobile || tree[0].Label != "移动端" || tree[0].NodeType != core.PermissionNodeScope {
		t.Fatalf("移动端根节点不符合预期: %+v", tree[0])
	}
	if tree[1].Key != core.PermissionScopeAdmin || tree[1].Label != "管理端" || tree[1].NodeType != core.PermissionNodeScope {
		t.Fatalf("管理端根节点不符合预期: %+v", tree[1])
	}

	mobile := make(map[string]string)
	var mobileOrder []string
	collectPermissionTreeLeaves(tree[:1], core.PermissionScopeMobile, mobile, &mobileOrder)
	admin := make(map[string]string)
	var adminOrder []string
	collectPermissionTreeLeaves(tree[1:], core.PermissionScopeAdmin, admin, &adminOrder)

	wantMobile := []string{"application.view", "application.create", "application.approve", "map.live", "map.overview", "complaint.handle"}
	wantAdmin := []string{"account.view", "account.manage", "permission.view", "permission.manage", "map.view", "map.sync", "district.view", "district.manage", "flow.view", "flow.manage"}
	if len(mobileOrder) != len(wantMobile) {
		t.Fatalf("移动端权限数量 %d，期望 %d: %v", len(mobileOrder), len(wantMobile), mobileOrder)
	}
	for i, code := range wantMobile {
		if mobileOrder[i] != code {
			t.Fatalf("移动端第 %d 个权限码为 %s，期望 %s", i+1, mobileOrder[i], code)
		}
	}
	if len(adminOrder) != len(wantAdmin) {
		t.Fatalf("管理端权限数量 %d，期望 %d: %v", len(adminOrder), len(wantAdmin), adminOrder)
	}
	for i, code := range wantAdmin {
		if adminOrder[i] != code {
			t.Fatalf("管理端第 %d 个权限码为 %s，期望 %s", i+1, adminOrder[i], code)
		}
	}

	// 所有叶子键唯一、权限名称取目录表
	seenKeys := make(map[string]bool)
	var walk func(nodes []core.PermissionNodeVO, depth int)
	walk = func(nodes []core.PermissionNodeVO, depth int) {
		for _, node := range nodes {
			if node.Key == "" {
				t.Fatalf("存在空 key 节点: %+v", node)
			}
			if seenKeys[node.Key] {
				t.Fatalf("节点 key 重复: %s", node.Key)
			}
			seenKeys[node.Key] = true
			if depth == 1 && node.NodeType != core.PermissionNodeScope {
				t.Fatalf("第 1 层应为端节点，实际 %s %s", node.Key, node.NodeType)
			}
			if depth == 2 && node.NodeType != core.PermissionNodeModule {
				t.Fatalf("第 2 层应为模块节点，实际 %s %s", node.Key, node.NodeType)
			}
			if depth == 3 && node.NodeType != core.PermissionNodePage {
				t.Fatalf("第 3 层应为页面节点，实际 %s %s", node.Key, node.NodeType)
			}
			if node.NodeType == core.PermissionNodePermission {
				if depth != 4 {
					t.Fatalf("权限叶子 %s 位于第 %d 层，期望第 4 层", node.Key, depth)
				}
				if node.PermissionCode == "" || node.Label == "" || node.Description == "" {
					t.Fatalf("权限叶子信息不完整: %+v", node)
				}
			}
			walk(node.Children, depth+1)
		}
	}
	walk(tree, 1)
	if len(mobile)+len(admin) != len(testPermissionCatalog) {
		t.Fatalf("权限码覆盖 %d 项，期望 %d 项", len(mobile)+len(admin), len(testPermissionCatalog))
	}

	// 页面路径映射到对应页面节点
	findPage := func(root core.PermissionNodeVO, key string) *core.PermissionNodeVO {
		for _, module := range root.Children {
			for _, page := range module.Children {
				if page.Key == key {
					return &page
				}
			}
		}
		return nil
	}
	applyPage := findPage(tree[0], "mobile.occupy.apply")
	if applyPage == nil || applyPage.Path == "" || applyPage.Children[0].PermissionCode != "application.create" {
		t.Fatalf("新建 / 修改占道申请页面映射不正确: %+v", applyPage)
	}
	accountPage := findPage(tree[1], "admin.account.list")
	if accountPage == nil || accountPage.Path != "/admin/accounts" || accountPage.Children[0].PermissionCode != "account.view" {
		t.Fatalf("账号列表页面映射不正确: %+v", accountPage)
	}
	districtPage := findPage(tree[1], "admin.district.view")
	if districtPage == nil || districtPage.Path != "/admin/districts" || districtPage.Children[0].PermissionCode != "district.view" {
		t.Fatalf("划片区管理页面映射不正确: %+v", districtPage)
	}
}

// 目录中未登记的权限码兜底归入「未归类权限」，缺席的权限码不会产生空分组。
func TestBuildPermissionTreeFallback(t *testing.T) {
	tree := buildPermissionTree([]core.PermissionVO{
		{Code: "custom.extra", Name: "扩展权限", Description: "未登记在目录树里的权限", SortNo: 99},
	})
	if len(tree) != 3 {
		t.Fatalf("期望 3 个根节点（移动端 / 管理端 / 未归类），实际 %d", len(tree))
	}
	other := tree[2]
	if other.Key != "other" || other.Label != "未归类权限" {
		t.Fatalf("未归类根节点不符合预期: %+v", other)
	}
	if len(other.Children) != 1 || other.Children[0].PermissionCode != "custom.extra" || other.Children[0].Label != "扩展权限" {
		t.Fatalf("未归类权限项不符合预期: %+v", other.Children)
	}
	// 目录里没有权限项时，端根节点下不出现空模块 / 空页面
	for _, root := range tree[:2] {
		if len(root.Children) != 0 {
			t.Fatalf("%s 端在无目录项时不应产生子节点: %+v", root.Key, root.Children)
		}
	}
}
