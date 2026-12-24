package svc

import "roadoccupy.local/server/internal/core"

/*
权限目录树定义（管理台「权限管理」模块展示与勾选使用）

目录按「端 → 模块（一级页面）→ 页面 / 功能分区 → 权限项」逐级组织：

	移动端（mobile）
	  占道业务
	    占道申请与审批列表 / 详情 → application.view
	    新建 / 修改占道申请     → application.create
	    审批处理                → application.approve
	  地图查看
	    实时地图                → map.live
	    占道总图                → map.overview
	  现场投诉
	    处理现场投诉（历史能力） → complaint.handle
	管理端（admin，管理员桌面管理台）
	  账号管理
	    账号列表                → account.view
	    账号维护                → account.manage
	  权限管理
	    角色权限 / 账号授权      → permission.view
	    权限配置维护            → permission.manage
  地图管理
    地图版本与更新记录       → map.view
    同步源系统地图          → map.sync
  地图道路划片区管理
    片区列表 / 地图查看      → district.view
    片区维护（划分 / 绑定）   → district.manage
  流程节点
	    流程节点列表            → flow.view
	    流程节点维护            → flow.manage

约束：
  - 权限项叶子节点只引用 sys_permission.code，权限名称与说明以数据库目录为准；
  - 每个权限码在树中只出现一次，未在种子中登记的目录项会兜底放入「未归类权限」；
  - 角色授权、账号授权与保存校验仍按扁平权限码数组工作，树仅提供层级分组与勾选回显。
*/

type permissionTreeSeed struct {
	Key         string
	Label       string
	Path        string
	Description string
	// Code 非空表示权限项叶子节点；为空表示分组节点（模块 / 页面）。
	Code     string
	Children []permissionTreeSeed
}

type permissionScopeSeed struct {
	Key         string
	Label       string
	Description string
	Modules     []permissionTreeSeed
}

func permLeaf(code string) permissionTreeSeed {
	return permissionTreeSeed{Code: code}
}

var permissionScopeSeeds = []permissionScopeSeed{
	{
		Key:         core.PermissionScopeMobile,
		Label:       "移动端",
		Description: "业务审批 App：劳务分包 / 片区经理 / 场保部管理员",
		Modules: []permissionTreeSeed{
			{
				Key:         "mobile.occupy",
				Label:       "占道业务",
				Path:        "/labor、/manager",
				Description: "占道申请、审批相关页面",
				Children: []permissionTreeSeed{
					{
						Key:         "mobile.occupy.view",
						Label:       "占道申请与审批列表 / 详情",
						Path:        "/labor、/labor/app/:id、/manager、/manager/app/:id",
						Description: "劳务端申请列表与详情、管理端审批列表与详情",
						Children:    []permissionTreeSeed{permLeaf("application.view")},
					},
					{
						Key:         "mobile.occupy.apply",
						Label:       "新建 / 修改占道申请",
						Path:        "/labor/new、/labor/edit/:id、/labor/pick",
						Description: "填写申请、选择占道位置并提交（劳务端）",
						Children:    []permissionTreeSeed{permLeaf("application.create")},
					},
					{
						Key:         "mobile.occupy.approve",
						Label:       "审批处理（详情 / 编辑本单 / 冲突对比）",
						Path:        "/manager/app/:id、/manager/edit/:id、/manager/conflict/:featureId",
						Description: "审批通过 / 驳回、编辑本单与同路段冲突处置",
						Children:    []permissionTreeSeed{permLeaf("application.approve")},
					},
				},
			},
			{
				Key:         "mobile.map",
				Label:       "地图查看",
				Path:        "/labor/live、/manager/live、/map",
				Description: "实时地图与占道总图",
				Children: []permissionTreeSeed{
					{
						Key:         "mobile.map.live",
						Label:       "实时地图",
						Path:        "/labor/live、/manager/live",
						Description: "查看当前时刻正在占道的点位",
						Children:    []permissionTreeSeed{permLeaf("map.live")},
					},
					{
						Key:         "mobile.map.overview",
						Label:       "占道总图",
						Path:        "/map",
						Description: "按日期与时段查看占道汇总；劳务分包（含通用分包）只读查看，场保部可一键审批",
						Children:    []permissionTreeSeed{permLeaf("map.overview")},
					},
				},
			},
			{
				Key:         "mobile.complaint",
				Label:       "现场投诉",
				Description: "投诉页面已下线，权限码保留以兼容既有角色配置与校验",
				Children: []permissionTreeSeed{
					{
						Key:         "mobile.complaint.handle",
						Label:       "处理现场投诉（历史能力）",
						Description: "保留的历史权限项，不归属当前移动端页面",
						Children:    []permissionTreeSeed{permLeaf("complaint.handle")},
					},
				},
			},
		},
	},
	{
		Key:         core.PermissionScopeAdmin,
		Label:       "管理端",
		Description: "管理员桌面管理台（仅超级管理员登录，配置业务账号的权限目录）",
		Modules: []permissionTreeSeed{
			{
				Key:         "admin.account",
				Label:       "账号管理",
				Path:        "/admin/accounts",
				Description: "维护平台登录账号",
				Children: []permissionTreeSeed{
					{
						Key:         "admin.account.list",
						Label:       "账号列表",
						Path:        "/admin/accounts",
						Description: "查询、筛选并查看账号资料",
						Children:    []permissionTreeSeed{permLeaf("account.view")},
					},
					{
						Key:         "admin.account.manage",
						Label:       "账号维护（新增 / 编辑弹窗）",
						Path:        "/admin/accounts",
						Description: "新增、编辑、重置密码、启用停用与删除账号",
						Children:    []permissionTreeSeed{permLeaf("account.manage")},
					},
				},
			},
			{
				Key:         "admin.permission",
				Label:       "权限管理",
				Path:        "/admin/permissions",
				Description: "角色权限与账号授权",
				Children: []permissionTreeSeed{
					{
						Key:         "admin.permission.view",
						Label:       "角色权限 / 账号授权",
						Path:        "/admin/permissions",
						Description: "查看内置角色权限与账号授权列表",
						Children:    []permissionTreeSeed{permLeaf("permission.view")},
					},
					{
						Key:         "admin.permission.manage",
						Label:       "权限配置维护",
						Path:        "/admin/permissions",
						Description: "保存角色权限与账号额外授权",
						Children:    []permissionTreeSeed{permLeaf("permission.manage")},
					},
				},
			},
			{
				Key:         "admin.map",
				Label:       "地图管理",
				Path:        "/admin/maps",
				Description: "地图版本与同步记录",
				Children: []permissionTreeSeed{
					{
						Key:         "admin.map.view",
						Label:       "地图版本与更新记录",
						Path:        "/admin/maps",
						Description: "查看当前地图版本、历史版本与同步记录",
						Children:    []permissionTreeSeed{permLeaf("map.view")},
					},
					{
						Key:         "admin.map.sync",
						Label:       "同步源系统地图",
						Path:        "/admin/maps",
						Description: "从源系统拉取最新地图版本并生成快照",
						Children:    []permissionTreeSeed{permLeaf("map.sync")},
					},
				},
			},
			{
				Key:         "admin.district",
				Label:       "地图道路划片区管理",
				Path:        "/admin/districts",
				Description: "在地图上划分道路片区并维护道路范围与账号绑定",
				Children: []permissionTreeSeed{
					{
						Key:         "admin.district.view",
						Label:       "片区列表 / 地图查看",
						Path:        "/admin/districts",
						Description: "查看道路片区、片区道路范围与绑定账号",
						Children:    []permissionTreeSeed{permLeaf("district.view")},
					},
					{
						Key:         "admin.district.manage",
						Label:       "片区维护（划分 / 编辑 / 删除与绑定）",
						Path:        "/admin/districts",
						Description: "创建、编辑、删除道路片区，维护道路范围与账号绑定",
						Children:    []permissionTreeSeed{permLeaf("district.manage")},
					},
				},
			},
			{
				Key:         "admin.flow",
				Label:       "流程节点",
				Path:        "/admin/flow",
				Description: "申请流程节点配置",
				Children: []permissionTreeSeed{
					{
						Key:         "admin.flow.view",
						Label:       "流程节点列表",
						Path:        "/admin/flow",
						Description: "查看申请流程节点、节点类型与负责角色",
						Children:    []permissionTreeSeed{permLeaf("flow.view")},
					},
					{
						Key:         "admin.flow.manage",
						Label:       "流程节点维护（新增 / 编辑弹窗）",
						Path:        "/admin/flow",
						Description: "新增、编辑、启停、排序与删除扩展节点",
						Children:    []permissionTreeSeed{permLeaf("flow.manage")},
					},
				},
			},
		},
	},
}

// buildPermissionTree 用 sys_permission 目录填充种子树，生成「端 → 模块 → 页面 → 权限项」的权限目录树。
// 目录中未登记的权限码兜底归入「未归类权限」；种子里引用了但目录中不存在的权限码会被跳过，
// 保证树上出现的权限码都可以通过角色 / 账号授权的保存校验。
func buildPermissionTree(permissions []core.PermissionVO) []core.PermissionNodeVO {
	byCode := make(map[string]core.PermissionVO, len(permissions))
	for _, permission := range permissions {
		byCode[permission.Code] = permission
	}
	used := make(map[string]bool, len(permissions))

	roots := make([]core.PermissionNodeVO, 0, len(permissionScopeSeeds)+1)
	for _, scopeSeed := range permissionScopeSeeds {
		root := core.PermissionNodeVO{
			Key:         scopeSeed.Key,
			Label:       scopeSeed.Label,
			NodeType:    core.PermissionNodeScope,
			Scope:       scopeSeed.Key,
			Description: scopeSeed.Description,
		}
		for _, moduleSeed := range scopeSeed.Modules {
			if built := buildPermissionSeedNode(moduleSeed, scopeSeed.Key, 1, byCode, used); built != nil {
				root.Children = append(root.Children, *built)
			}
		}
		roots = append(roots, root)
	}

	var leftovers []core.PermissionVO
	for _, permission := range permissions {
		if !used[permission.Code] {
			leftovers = append(leftovers, permission)
		}
	}
	if len(leftovers) > 0 {
		other := core.PermissionNodeVO{
			Key:         "other",
			Label:       "未归类权限",
			NodeType:    core.PermissionNodeScope,
			Scope:       "other",
			Description: "未在权限目录树中登记的权限项，请检查权限目录配置",
		}
		for _, permission := range leftovers {
			other.Children = append(other.Children, permissionLeafNode(permission, "other"))
		}
		roots = append(roots, other)
	}
	return roots
}

func buildPermissionSeedNode(seed permissionTreeSeed, scope string, depth int,
	byCode map[string]core.PermissionVO, used map[string]bool) *core.PermissionNodeVO {
	if seed.Code != "" {
		permission, ok := byCode[seed.Code]
		if !ok || used[seed.Code] {
			return nil
		}
		used[seed.Code] = true
		leaf := permissionLeafNode(permission, scope)
		return &leaf
	}

	nodeType := core.PermissionNodePage
	if depth == 1 {
		nodeType = core.PermissionNodeModule
	}
	node := core.PermissionNodeVO{
		Key:         seed.Key,
		Label:       seed.Label,
		NodeType:    nodeType,
		Scope:       scope,
		Path:        seed.Path,
		Description: seed.Description,
	}
	for _, childSeed := range seed.Children {
		if child := buildPermissionSeedNode(childSeed, scope, depth+1, byCode, used); child != nil {
			node.Children = append(node.Children, *child)
		}
	}
	// 目录里不存在对应权限码的分组节点不展示，避免出现没有可授权项的孤立目录
	if len(node.Children) == 0 {
		return nil
	}
	return &node
}

func permissionLeafNode(permission core.PermissionVO, scope string) core.PermissionNodeVO {
	label := permission.Name
	if label == "" {
		label = permission.Code
	}
	return core.PermissionNodeVO{
		Key:            "perm:" + permission.Code,
		Label:          label,
		NodeType:       core.PermissionNodePermission,
		Scope:          scope,
		PermissionCode: permission.Code,
		Description:    permission.Description,
	}
}
