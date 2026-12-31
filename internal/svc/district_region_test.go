package svc

import (
	"strings"
	"testing"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

func rectRegion(id int64, name string, minX, minY, maxX, maxY float64) data.DistrictRegion {
	return data.DistrictRegion{
		ID:   id,
		Name: name,
		RegionPoints: [][2]float64{
			{minX, minY}, {maxX, minY}, {maxX, maxY}, {minX, maxY},
		},
	}
}

func TestPlanDistrictRoadsKeepsSingleDistrictRoad(t *testing.T) {
	regions := []data.DistrictRegion{
		rectRegion(1, "A区", 0, 0, 100, 100),
		rectRegion(2, "B区", 100, 0, 200, 100),
	}
	roads := []*core.Road{
		{FeatureID: "L1", Name: "1#路", PointsJSON: `[[10,50],[80,50]]`},
	}
	plan := PlanDistrictRoads(regions, roads, 400)
	if plan.SplitRoads != 0 || len(plan.Pieces) != 0 {
		t.Fatalf("片区内道路不应被打断：split=%d pieces=%d", plan.SplitRoads, len(plan.Pieces))
	}
	if !containsString(plan.Assignments[1], "L1") || len(plan.Assignments[2]) != 0 {
		t.Fatalf("道路应只归属 A 区：%v", plan.Assignments)
	}
}

func TestPlanDistrictRoadsSplitsCrossingRoad(t *testing.T) {
	regions := []data.DistrictRegion{
		rectRegion(1, "A区", 0, 0, 100, 100),
		rectRegion(2, "B区", 100, 0, 200, 100),
		rectRegion(3, "C区", 200, 0, 300, 100),
		rectRegion(4, "D区", 300, 0, 400, 100),
	}
	roads := []*core.Road{
		{FeatureID: "L4541", Name: "5#储能电芯车间南路", Area: "中部", RoadType: "ROAD",
			PointsJSON: `[[10,50],[390,50]]`, LengthM: 380, AllowHalf: true, SortNo: 27},
	}
	plan := PlanDistrictRoads(regions, roads, 400)
	if plan.SplitRoads != 1 || len(plan.Pieces) != 4 {
		t.Fatalf("跨四区道路应打断为 4 段：split=%d pieces=%d", plan.SplitRoads, len(plan.Pieces))
	}
	if len(plan.Assignments) != 4 {
		t.Fatalf("四个片区应各分到一段：%v", plan.Assignments)
	}
	seen := map[string]bool{}
	totalLength := 0.0
	for _, piece := range plan.Pieces {
		road := piece.Road
		if seen[road.FeatureID] {
			t.Fatalf("分段 id 重复：%s", road.FeatureID)
		}
		seen[road.FeatureID] = true
		if road.ParentFeatureID != "L4541" {
			t.Fatalf("分段应记录原始道路 id：%+v", road)
		}
		if road.Name != "5#储能电芯车间南路" {
			t.Fatalf("分段道路名称必须与原道路一致：%q", road.Name)
		}
		if !strings.HasPrefix(road.FeatureID, "L4541-") {
			t.Fatalf("分段 id 应以原 id 开头：%s", road.FeatureID)
		}
		if road.LengthM < 80 || road.LengthM > 110 {
			t.Fatalf("分段长度应在 80~110 之间：%v", road.LengthM)
		}
		totalLength += road.LengthM
		if len(piece.RegionIDs) != 1 {
			t.Fatalf("跨区路段应只归属覆盖它的一个片区：%v", piece.RegionIDs)
		}
		if !containsString(plan.Assignments[piece.RegionIDs[0]], road.FeatureID) {
			t.Fatalf("分段 %s 未归属片区 %v", road.FeatureID, piece.RegionIDs)
		}
	}
	if totalLength < 375 || totalLength > 385 {
		t.Fatalf("各分段长度之和应接近原道路长度 380：%v", totalLength)
	}
	// 每个片区只管理一段，且没有任何 id 被两个片区共用
	total := 0
	for regionID, ids := range plan.Assignments {
		total += len(ids)
		if len(ids) != 1 {
			t.Fatalf("片区 %d 应只分到 1 段：%v", regionID, ids)
		}
	}
	if total != 4 {
		t.Fatalf("归属总数应为 4：%v", plan.Assignments)
	}
}

func TestPlanDistrictRoadsBoundaryRoadSharedByAdjacentRegions(t *testing.T) {
	regions := []data.DistrictRegion{
		rectRegion(1, "A区", 0, 0, 100, 100),
		rectRegion(2, "B区", 100, 0, 200, 100),
	}
	roads := []*core.Road{
		{FeatureID: "border", Name: "边界路", PointsJSON: `[[100.2,5],[100.2,95]]`, LengthM: 90},
	}
	plan := PlanDistrictRoads(regions, roads, 400)
	if plan.SplitRoads != 0 || len(plan.Pieces) != 0 {
		t.Fatalf("沿边界道路不打断：split=%d pieces=%d", plan.SplitRoads, len(plan.Pieces))
	}
	if !containsString(plan.Assignments[1], "border") || !containsString(plan.Assignments[2], "border") {
		t.Fatalf("交界道路应同时归属两侧片区：%v", plan.Assignments)
	}
}

func TestPlanDistrictRoadsBoundaryRoadKeepsSingleWhenEdgeOffset(t *testing.T) {
	// 复现 6#成品仓库西路：道路中心线贴着 C / D 边界（边界按道路边缘绘制，与中心线有不到 1 个
	// 地图单位的偏差），道路北端只压到 D 区、南端只压到 C 区，中段两侧都压到。
	// 这种沿边界延伸的道路应整条作为交界道路共用，不能因局部压线差异被拆成两段。
	regions := []data.DistrictRegion{
		{ID: 3, Name: "C区", RegionPoints: [][2]float64{{0, 0}, {100, 0}, {100, 252}, {101, 293}, {0, 293}}},
		{ID: 4, Name: "D区", RegionPoints: [][2]float64{{100, 16}, {150, 16}, {150, 283}, {100, 283}}},
	}
	roads := []*core.Road{
		{FeatureID: "L4678", Name: "6#成品仓库西路", PointsJSON: `[[100.8,251.4],[100.9,264.1],[101.1,292]]`, LengthM: 113},
		{FeatureID: "L4680", Name: "成品仓库南路", PointsJSON: `[[148,253],[130,285],[101.1,292],[10,292]]`, LengthM: 562},
	}
	plan := PlanDistrictRoads(regions, roads, 400)
	if plan.SplitRoads != 1 || len(plan.Pieces) != 2 {
		t.Fatalf("仅跨区道路应被打断：split=%d pieces=%d", plan.SplitRoads, len(plan.Pieces))
	}
	for _, piece := range plan.Pieces {
		if piece.Road.ParentFeatureID == "L4678" {
			t.Fatalf("沿边界道路不应拆段：%s", piece.Road.FeatureID)
		}
	}
	if !containsString(plan.Assignments[3], "L4678") || !containsString(plan.Assignments[4], "L4678") {
		t.Fatalf("6#成品仓库西路应整条同时归属 C 区与 D 区：%v", plan.Assignments)
	}
	if containsString(plan.Assignments[3], "L4680") || containsString(plan.Assignments[4], "L4680") {
		t.Fatalf("跨区道路应以分段形式归属：%v", plan.Assignments)
	}
}

func TestPlanDistrictRoadsOnePiecePerRegion(t *testing.T) {
	// 道路一段沿两片区交界、另一段只在一个片区内（如 5#储能电芯车间东路）：
	// 每个片区各分到一段，同一片区内同一条道路不会出现多个同名分段。
	regions := []data.DistrictRegion{
		{ID: 2, Name: "B区", RegionPoints: [][2]float64{{0, 0}, {100, 0}, {100, 100}, {0, 100}}},
		{ID: 3, Name: "C区", RegionPoints: [][2]float64{{0, 0}, {100, 0}, {100, 40}, {0, 40}}},
	}
	roads := []*core.Road{
		{FeatureID: "L4689", Name: "5#储能电芯车间东路", PointsJSON: `[[50,0],[50,100]]`, LengthM: 200},
	}
	plan := PlanDistrictRoads(regions, roads, 400)
	if plan.SplitRoads != 1 || len(plan.Pieces) != 2 {
		t.Fatalf("应拆为 2 段（每个片区一段）：split=%d pieces=%d", plan.SplitRoads, len(plan.Pieces))
	}
	if len(plan.Assignments[2]) != 1 || len(plan.Assignments[3]) != 1 {
		t.Fatalf("每个片区应只分到一段：%v", plan.Assignments)
	}
	for _, piece := range plan.Pieces {
		if piece.Road.Name != "5#储能电芯车间东路" {
			t.Fatalf("分段名称应与原道路一致：%q", piece.Road.Name)
		}
		if len(piece.RegionIDs) != 1 {
			t.Fatalf("跨片区道路的分段应各归一个片区：%v", piece.RegionIDs)
		}
		if piece.RegionIDs[0] == 2 && (piece.Road.LengthM < 195 || piece.Road.LengthM > 205) {
			t.Fatalf("B 区应拿到整条道路：%v", piece.Road.LengthM)
		}
		if piece.RegionIDs[0] == 3 && (piece.Road.LengthM < 75 || piece.Road.LengthM > 85) {
			t.Fatalf("C 区应拿到道路前 40%%：%v", piece.Road.LengthM)
		}
	}
}

func TestPlanDistrictRoadsScalesSegmentLengthToMeters(t *testing.T) {
	// 地图坐标长度 380、源系统长度 760 米：分段长度应按同比例换算为米，而不是保留地图坐标长度
	regions := []data.DistrictRegion{
		rectRegion(1, "A区", 0, 0, 200, 100),
		rectRegion(2, "B区", 200, 0, 400, 100),
	}
	roads := []*core.Road{
		{FeatureID: "L1", Name: "跨区路", PointsJSON: `[[20,50],[380,50]]`, LengthM: 760},
	}
	plan := PlanDistrictRoads(regions, roads, 400)
	if plan.SplitRoads != 1 || len(plan.Pieces) != 2 {
		t.Fatalf("应打断为 2 段：split=%d pieces=%d", plan.SplitRoads, len(plan.Pieces))
	}
	for _, piece := range plan.Pieces {
		if piece.Road.LengthM < 375 || piece.Road.LengthM > 385 {
			t.Fatalf("分段长度应按米换算为约 380：%v", piece.Road.LengthM)
		}
	}
}

func TestPlanDistrictRoadsFallsBackToNearest(t *testing.T) {
	regions := []data.DistrictRegion{
		rectRegion(1, "左区", 0, 0, 100, 100),
		rectRegion(2, "右区", 200, 0, 300, 100),
	}
	roads := []*core.Road{
		{FeatureID: "far_left", Name: "左外路", PointsJSON: `[[-80,50],[-40,50]]`},
		{FeatureID: "near_right", Name: "右外路", PointsJSON: `[[330,50],[360,50]]`},
	}
	plan := PlanDistrictRoads(regions, roads, 400)
	if !containsString(plan.Assignments[1], "far_left") || containsString(plan.Assignments[2], "far_left") {
		t.Fatalf("片区外道路应兜底划给最近的左区：%v", plan.Assignments)
	}
	if !containsString(plan.Assignments[2], "near_right") || containsString(plan.Assignments[1], "near_right") {
		t.Fatalf("片区外道路应兜底划给最近的右区：%v", plan.Assignments)
	}
}

func TestPlanDistrictRoadsScalesWithViewWidth(t *testing.T) {
	// 地图尺寸翻倍时坐标也翻倍：阈值按 viewW/400 等比缩放，分段结果保持一致
	regions := []data.DistrictRegion{
		rectRegion(1, "A区", 0, 0, 200, 200),
		rectRegion(2, "B区", 200, 0, 400, 200),
	}
	roads := []*core.Road{
		{FeatureID: "cross", Name: "跨区路", PointsJSON: `[[20,100],[380,100]]`},
	}
	plan := PlanDistrictRoads(regions, roads, 800)
	if plan.SplitRoads != 1 || len(plan.Pieces) != 2 {
		t.Fatalf("按 2 倍坐标缩放后应打断为 2 段：split=%d pieces=%d", plan.SplitRoads, len(plan.Pieces))
	}
	if !containsString(plan.Assignments[1], "cross-1") || !containsString(plan.Assignments[2], "cross-2") {
		t.Fatalf("缩放后分段归属不正确：%v", plan.Assignments)
	}
}

func TestNearestArcOnPolylineAndSlice(t *testing.T) {
	points := [][2]float64{{0, 0}, {100, 0}, {100, 100}}
	arc, distance := nearestArcOnPolyline(points, [2]float64{50, 3})
	if distance != 3 {
		t.Fatalf("最近距离应为 3，得到 %v", distance)
	}
	if arc != 50 {
		t.Fatalf("最近点里程应为 50，得到 %v", arc)
	}
	before := slicePolylineByArc(points, 0, arc)
	after := slicePolylineByArc(points, arc, polylineLength(points))
	if len(before) != 2 || len(after) < 3 {
		t.Fatalf("分段折线顶点数不正确：before=%v after=%v", before, after)
	}
	if before[1][0] != 50 || after[0][0] != 50 {
		t.Fatalf("分段接点应为点击投影位置 (50,0)：before=%v after=%v", before, after)
	}
	if got := polylineLength(before) + polylineLength(after); got < 199.9 || got > 200.1 {
		t.Fatalf("两段长度之和应等于原路长度 200，得到 %v", got)
	}
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
