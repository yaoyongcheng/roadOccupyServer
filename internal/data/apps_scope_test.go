package data

import (
	"strings"
	"testing"

	"roadoccupy.local/server/internal/core"
)

// 片区经理管辖道路范围必须落在 WHERE 里，且未配置道路时返回空集而不是全量。
func TestBuildAppWhereAreaRoadScope(t *testing.T) {
	where, args := buildAppWhere(AppFilter{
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
	if len(args) != 3 || args[0] != "L4483" || args[1] != "L4461" || args[2] != string(core.StatusPending) {
		t.Fatalf("管辖道路参数不正确：%v", args)
	}

	emptyWhere, emptyArgs := buildAppWhere(AppFilter{
		Statuses:     []core.AppStatus{core.StatusPending},
		HasRoadScope: true,
		RoadScopeIDs: []string{},
	})
	if !strings.Contains(emptyWhere, "1 = 0") || len(emptyArgs) != 1 || emptyArgs[0] != string(core.StatusPending) {
		t.Fatalf("未配置道路时应返回空集：where=%s args=%v", emptyWhere, emptyArgs)
	}

	unscopedWhere, _ := buildAppWhere(AppFilter{})
	if strings.Contains(unscopedWhere, "1 = 0") {
		t.Fatalf("非片区经理 / 未启用道路范围不应附加限制：%s", unscopedWhere)
	}
}
