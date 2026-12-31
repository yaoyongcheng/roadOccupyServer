package data

import (
	"context"
	"strings"
	"testing"

	"roadoccupy.local/server/internal/core"
)

// 片区经理管辖道路范围必须落在 WHERE 里，且未配置道路时返回空集而不是全量。
func TestBuildAppWhereAreaRoadScope(t *testing.T) {
	where, args := buildAppWhere(context.Background(), AppFilter{
		Statuses:     []core.AppStatus{core.StatusPending},
		HasRoadScope: true,
		RoadScopeIDs: []string{"L4483", "L4461"},
	})
	if !strings.Contains(where, "select s_scope.feature_id from occupy_segment s_scope") ||
		!strings.Contains(where, "order by s_scope.sort_no, s_scope.id limit 1") ||
		!strings.Contains(where, "in (?, ?)") {
		t.Fatalf("缺少按首段道路归属片区的条件：%s", where)
	}
	if strings.Contains(where, "exists (select 1 from occupy_segment s_scope") {
		t.Fatalf("不应再按任一路段命中判断片区：%s", where)
	}
	if len(args) != 4 || args[0] != "chuneng2" || args[1] != "L4483" || args[2] != "L4461" || args[3] != string(core.StatusPending) {
		t.Fatalf("管辖道路参数不正确：%v", args)
	}

	emptyWhere, emptyArgs := buildAppWhere(context.Background(), AppFilter{
		Statuses:     []core.AppStatus{core.StatusPending},
		HasRoadScope: true,
		RoadScopeIDs: []string{},
	})
	if !strings.Contains(emptyWhere, "1 = 0") || len(emptyArgs) != 2 || emptyArgs[0] != "chuneng2" || emptyArgs[1] != string(core.StatusPending) {
		t.Fatalf("未配置道路时应返回空集：where=%s args=%v", emptyWhere, emptyArgs)
	}

	unscopedWhere, _ := buildAppWhere(context.Background(), AppFilter{})
	if strings.Contains(unscopedWhere, "1 = 0") {
		t.Fatalf("非片区经理 / 未启用道路范围不应附加限制：%s", unscopedWhere)
	}
}

// 有占道区域范围时：带区域单据按区域命中，历史无区域单据才回退首段道路。
func TestBuildAppWhereDistrictScope(t *testing.T) {
	where, args := buildAppWhere(context.Background(), AppFilter{
		Statuses:         []core.AppStatus{core.StatusPending},
		HasRoadScope:     true,
		RoadScopeIDs:     []string{"L4461"},
		DistrictScopeIDs: []int64{1},
	})
	if !strings.Contains(where, "a.district_id in (?)") ||
		!strings.Contains(where, "a.district_id is null and") ||
		!strings.Contains(where, "order by s_scope.sort_no, s_scope.id limit 1") {
		t.Fatalf("缺少按占道区域 + 历史首段道路兜底的范围条件：%s", where)
	}
	if len(args) != 4 || args[0] != "chuneng2" || args[1] != int64(1) || args[2] != "L4461" || args[3] != string(core.StatusPending) {
		t.Fatalf("区域范围参数不正确：%v", args)
	}

	onlyDistrictWhere, onlyArgs := buildAppWhere(context.Background(), AppFilter{
		Statuses:         []core.AppStatus{core.StatusPending},
		HasRoadScope:     true,
		DistrictScopeIDs: []int64{1, 2},
	})
	if !strings.Contains(onlyDistrictWhere, "a.district_id in (?, ?)") || strings.Contains(onlyDistrictWhere, "occupy_segment") {
		t.Fatalf("仅有区域绑定时不应附加道路子查询：%s", onlyDistrictWhere)
	}
	if len(onlyArgs) != 4 || onlyArgs[0] != "chuneng2" || onlyArgs[1] != int64(1) || onlyArgs[2] != int64(2) {
		t.Fatalf("区域参数顺序不正确：%v", onlyArgs)
	}
}
