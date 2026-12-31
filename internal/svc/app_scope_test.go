package svc

import (
	"testing"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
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

// 片区经理的单据归属按「首段占道道路」判断，与列表 SQL 的首段子查询同一口径：
// 跨片区单据归第一条道路所属片区，仅后续路段落在片区内不算命中。
func TestRoadScopeAllows(t *testing.T) {
	app := &core.Application{Segments: []core.ApplicationSegment{
		{FeatureID: "L4461", SortNo: 1},
		{FeatureID: "L4505", SortNo: 2},
	}}
	if roadScopeAllows([]string{"L4461", "L4483"}, app) != true {
		t.Fatal("首段道路在绑定片区内应放行")
	}
	if roadScopeAllows([]string{"L4505"}, app) != false {
		t.Fatal("仅后续路段在片区内不应放行（首段道路不在绑定片区）")
	}
	if roadScopeAllows([]string{}, app) != false {
		t.Fatal("未绑定任何片区道路时应全部拦截")
	}
	if roadScopeAllows([]string{"L4461"}, &core.Application{}) != false {
		t.Fatal("无占道路段的单据不命中任何片区")
	}
	if roadScopeAllows([]string{"L4461"}, nil) != false {
		t.Fatal("空单据不应放行")
	}
}

// 总图进入详情时按详情 VO 首段道路判断是否在绑定片区内（仅用于隐藏审核按钮）：
// 与 roadScopeAllows 同口径，首段命中才可审核。
func TestSegmentsInRoadScope(t *testing.T) {
	segments := []core.SegmentVO{{FeatureID: "L4461"}, {FeatureID: "L4505"}}
	if !segmentsInRoadScope([]string{"L4461"}, segments) {
		t.Fatal("首段道路在绑定片区内应命中")
	}
	if segmentsInRoadScope([]string{"L4505"}, segments) {
		t.Fatal("仅后续路段在片区内不应命中")
	}
	if segmentsInRoadScope([]string{"L4461"}, nil) {
		t.Fatal("无路段时不应命中")
	}
	if segmentsInRoadScope(nil, segments) {
		t.Fatal("未绑定片区道路时不应命中")
	}
	if segmentsInRoadScope([]string{"L4461"}, []core.SegmentVO{{FeatureID: ""}}) {
		t.Fatal("首段道路标识为空时不应命中")
	}
}

// 从占道总图气泡进入详情：劳务（含通用分包）可只读查看他人待审批 / 预审批 / 已审批单据；
// 草稿 / 已驳回他人单据与非总图路径仍拒绝。
func TestCanAccessApplicationFromMap(t *testing.T) {
	labor := &core.Principal{ID: 1, Role: core.RoleLabor}
	general := &core.Principal{ID: 2, Role: core.RoleLabor, Unit: "通用分包"}
	other := &core.Principal{ID: 99, Role: core.RoleLabor}

	for _, status := range []core.AppStatus{core.StatusPending, core.StatusSitePending, core.StatusApproved} {
		app := &core.Application{OwnerID: other.ID, Status: status}
		if !canAccessApplicationFromMap(labor, app, true) {
			t.Fatalf("普通劳务从总图进入应可查看他人 %s 单据", status)
		}
		if !canAccessApplicationFromMap(general, app, true) {
			t.Fatalf("通用分包从总图进入应可查看他人 %s 单据", status)
		}
	}
	for _, status := range []core.AppStatus{core.StatusDraft, core.StatusRejected} {
		app := &core.Application{OwnerID: other.ID, Status: status}
		if canAccessApplicationFromMap(labor, app, true) {
			t.Fatalf("他人 %s 单据不应通过总图入口查看", status)
		}
	}
	open := &core.Application{OwnerID: other.ID, Status: core.StatusPending}
	if canAccessApplicationFromMap(labor, open, false) {
		t.Fatal("非总图路径不应放宽他人单据访问")
	}
	if canAccessApplicationFromMap(&core.Principal{ID: 3, Role: core.RoleManager}, open, true) {
		t.Fatal("该放宽仅针对劳务视角")
	}
}

// 单据带占道区域时，片区经理只能访问 / 审批绑定片区内的单据：
// 即使首段道路落在其历史道路范围内，只要占道区域不是其绑定片区也不能放行。
func TestAreaManagerAllowsByDistrict(t *testing.T) {
	districtA := int64(1)
	districtB := int64(2)
	withA := &core.Application{
		DistrictID: &districtA,
		Segments:   []core.ApplicationSegment{{FeatureID: "L4461"}},
	}
	withBShared := &core.Application{
		DistrictID: &districtB,
		Segments:   []core.ApplicationSegment{{FeatureID: "L4465"}},
	}
	legacy := &core.Application{Segments: []core.ApplicationSegment{{FeatureID: "L4461"}}}

	if !areaManagerAllows([]int64{1}, []string{"L4461"}, withA) {
		t.Fatal("A区经理应可管理 A区 单据")
	}
	if areaManagerAllows([]int64{2}, []string{"L4461", "L4465"}, withA) {
		t.Fatal("B区经理不能管理 A区 单据（即使绑定道路含同一交界路）")
	}
	if !areaManagerAllows([]int64{2}, []string{"L4461", "L4465"}, withBShared) {
		t.Fatal("B区经理应可管理 B区 单据（含交界道路）")
	}
	if areaManagerAllows([]int64{1}, []string{"L4461", "L4465"}, withBShared) {
		t.Fatal("A区经理不能管理 B区 单据")
	}
	if !areaManagerAllows(nil, []string{"L4461"}, legacy) {
		t.Fatal("历史无区域单据仍按首段道路兜底放行")
	}
	if areaManagerAllows([]int64{1}, []string{"L4505"}, legacy) {
		t.Fatal("历史单据首段道路不在范围内时应拦截")
	}

	voA := []core.SegmentVO{{FeatureID: "L4461"}}
	if !detailInAreaScope([]int64{1}, nil, &districtA, voA) {
		t.Fatal("详情 VO 口径：A区经理应可审核 A区 单据")
	}
	if detailInAreaScope([]int64{2}, []string{"L4461"}, &districtA, voA) {
		t.Fatal("详情 VO 口径：B区经理不能审核 A区 单据")
	}
	if !detailInAreaScope(nil, []string{"L4461"}, nil, voA) {
		t.Fatal("详情 VO 口径：历史无区域单据回退首段道路判断")
	}
}

// 工作台汇总的范围条件必须整体复制：绑定片区（DistrictScopeIDs）、管辖道路
// （RoadScopeIDs）与启用标记缺一不可，缺 DistrictScopeIDs 会让仅绑定片区的
// 片区经理汇总退化成空集、待审批恒为 0，与列表返回的张数不一致。
func TestScopedAppFilterKeepsDistrictScope(t *testing.T) {
	scope := data.AppFilter{
		HasRoadScope:     true,
		RoadScopeIDs:     []string{"L4461"},
		DistrictScopeIDs: []int64{1, 2},
	}
	got := scopedAppFilter(scope)
	if !got.HasRoadScope || len(got.RoadScopeIDs) != 1 || got.RoadScopeIDs[0] != "L4461" {
		t.Fatalf("道路范围未复制：%+v", got)
	}
	if len(got.DistrictScopeIDs) != 2 || got.DistrictScopeIDs[0] != 1 || got.DistrictScopeIDs[1] != 2 {
		t.Fatalf("片区范围未复制：%+v", got)
	}

	onlyDistrict := scopedAppFilter(data.AppFilter{HasRoadScope: true, DistrictScopeIDs: []int64{3}})
	if len(onlyDistrict.RoadScopeIDs) != 0 || len(onlyDistrict.DistrictScopeIDs) != 1 {
		t.Fatalf("仅绑定片区的范围复制不正确：%+v", onlyDistrict)
	}
}
