package svc

import (
	"context"
	"log"
	"math"
	"strconv"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

/* --------------------- 地图更新后按片区边界重算道路范围 --------------------- */

// 片区边界多边形使用项目地图坐标系（当前地图 viewBox 宽 400）。
// 下面阈值以 viewW=400 为基准，其它尺寸的地图按 viewW/400 等比缩放：
//   - regionBoundaryTolerance：道路中心线距片区边界在此范围内视为「压在边界上」，
//     交界道路 / 沿边界道路在归属时同时具备两侧片区的候选资格；
//   - regionMinInsideLength：道路落在片区内的总长度下限，过滤只在拐角处擦到一点
//     的无关道路，同时作为打断后每段的最小长度（过短的碎段会并入相邻段）；
//   - regionSampleStep：沿道路中心线采样步长，用于判断每一小段落在哪个片区。
const (
	regionReferenceWidth    = 400.0
	regionBoundaryTolerance = 0.6
	regionMinInsideLength   = 6.0
	regionSampleStep        = 0.2
	// regionBoundaryRoadTolerance：判定「整条道路沿片区边界延伸」的加宽容差。
	// 片区边界多按道路边缘绘制（与道路中心线常有不到 1 个地图单位的偏差），
	// 若道路全程都贴着同一组片区的边界，则整条道路作为交界道路共用，不再因局部
	// 压线 / 未压线的抖动被拆成多段。
	regionBoundaryRoadTolerance = 1.5
	// regionBoundaryRoadCoverage：道路至少有这么长的比例贴近某片区边界，才视为沿该片区边界延伸。
	regionBoundaryRoadCoverage = 0.7
)

// RoadPiece 跨片区道路按片区边界打断后的其中一段。
// Road.FeatureID 为派生分段 id（原 id + "-" + 段序号），Name 与原道路保持一致。
// RegionIDs 为该段归属的片区：普通段只归属一个片区；沿片区边界的分段可同时归属相邻多个片区。
type RoadPiece struct {
	Road      *core.Road
	RegionIDs []int64
}

// DistrictRoadPlan 地图更新后片区道路重算结果：
//   - Assignments：片区 id → 该片区管理的道路/分段 id（沿边界道路 / 分段可同时归属多个片区）；
//   - Pieces：跨片区道路打断后需要落库的分段道路；
//   - SplitRoads：被打断的原始道路条数。
type DistrictRoadPlan struct {
	Assignments map[int64][]string
	Pieces      []RoadPiece
	SplitRoads  int
}

// PlanDistrictRoads 按片区边界多边形与最新地图道路，计算各片区道路范围：
//  1. 道路只落在一个片区内 → 整条道路归属该片区，不改 id；
//  2. 道路沿片区边界延伸 → 不打断，同时归属边界两侧的片区（交界道路共用）；
//  3. 道路跨多个片区 → 沿片区边界打断成多段，每段归属覆盖它的片区（名称沿用原道路）；
//  4. 兜底：未落入任何片区的道路划给距离最近的片区，保证地图上的道路不会遗漏。
func PlanDistrictRoads(regions []data.DistrictRegion, roads []*core.Road, viewW int) DistrictRoadPlan {
	plan := DistrictRoadPlan{
		Assignments: make(map[int64][]string, len(regions)),
		Pieces:      make([]RoadPiece, 0),
	}
	if len(regions) == 0 || len(roads) == 0 {
		return plan
	}
	scale := 1.0
	if viewW > 0 {
		scale = float64(viewW) / regionReferenceWidth
	}
	tolerance := regionBoundaryTolerance * scale
	boundaryRoadTolerance := regionBoundaryRoadTolerance * scale
	minLength := regionMinInsideLength * scale
	step := regionSampleStep * scale

	for _, road := range roads {
		if road == nil || road.FeatureID == "" {
			continue
		}
		points := ParseJSONPoints(road.PointsJSON)
		if len(points) < 2 {
			continue
		}
		regionIDs, pieces := planRoad(regions, road, points, tolerance, boundaryRoadTolerance, minLength, step)
		if len(pieces) == 0 {
			for _, regionID := range regionIDs {
				plan.Assignments[regionID] = append(plan.Assignments[regionID], road.FeatureID)
			}
			continue
		}
		plan.SplitRoads++
		for _, piece := range pieces {
			plan.Pieces = append(plan.Pieces, piece)
			for _, regionID := range piece.RegionIDs {
				plan.Assignments[regionID] = append(plan.Assignments[regionID], piece.Road.FeatureID)
			}
		}
	}
	return plan
}

// planRoad 计算单条道路的归属：
//   - 返回 (regionIDs, nil) 表示整条道路归属这些片区（不打断；沿边界道路可同时归属多个片区）；
//   - 返回 (nil, pieces) 表示道路跨多个片区，已打断为 pieces（每段归属覆盖它的片区）。
func planRoad(regions []data.DistrictRegion, road *core.Road, points [][2]float64,
	tolerance, boundaryRoadTolerance, minLength, step float64) ([]int64, []RoadPiece) {
	samples, total := samplePolyline(points, step)
	if len(samples) < 2 || total <= 0 {
		return []int64{regions[nearestRegionIndex(regions, points, step)].ID}, nil
	}

	claims := make([][]int, len(samples))
	claimLength := make([]float64, len(regions))
	for i, sample := range samples {
		weight := 0.0
		if i+1 < len(samples) {
			weight = samples[i+1].arc - sample.arc
		}
		for regionIndex, region := range regions {
			if pointWithinRegion(sample.point, region.RegionPoints, tolerance) {
				claims[i] = append(claims[i], regionIndex)
				claimLength[regionIndex] += weight
			}
		}
	}

	valid := make([]bool, len(regions))
	validCount := 0
	for regionIndex, length := range claimLength {
		if length >= minLength {
			valid[regionIndex] = true
			validCount++
		}
	}
	if validCount == 0 {
		return []int64{regions[nearestRegionIndex(regions, points, step)].ID}, nil
	}
	// 整条道路都贴着同一组片区的边界延伸（边界与道路中心线的偏差在加宽容差内）：
	// 判定为交界道路，整条同时归属这些片区，不打断。
	if total >= minLength {
		if shared := boundarySharedRegionIDs(regions, samples, total, boundaryRoadTolerance); len(shared) > 1 {
			return shared, nil
		}
	}
	if validCount == 1 {
		for regionIndex, ok := range valid {
			if ok {
				return []int64{regions[regionIndex].ID}, nil
			}
		}
	}

	// 跨片区道路：按片区拆分，每个有效片区各分到一段——取该片区在这条路上压到的
	// 完整区间（从进入该片区到离开该片区）。这样同一片区内同一条道路只有一个分段，
	// 选路页中同一条道路上的点位移动范围一致，不会被切成多段。
	mapLength := polylineLength(points)
	lengthScale := 1.0
	if mapLength > 0 && road.LengthM > 0 {
		lengthScale = road.LengthM / mapLength
	}

	spans := make([]regionArcSpan, len(regions))
	for i, sample := range samples {
		claimed := false
		for _, regionIndex := range claims[i] {
			if !valid[regionIndex] {
				continue
			}
			claimed = true
			spans[regionIndex].extend(sample.arc)
		}
		if !claimed {
			// 未压在任何有效片区内（例如道路有一段在片区外）：归到最近的片区，保证全程都有片区管理
			spans[nearestValidRegionIndex(regions, valid, sample.point)].extend(sample.arc)
		}
	}

	pieces := make([]RoadPiece, 0, len(regions))
	for regionIndex := range regions {
		span := spans[regionIndex]
		if !span.has || span.maxArc-span.minArc <= 0 {
			continue
		}
		piecePoints := slicePolylineByArc(points, span.minArc, span.maxArc)
		if len(piecePoints) < 2 {
			continue
		}
		length := polylineLength(piecePoints)
		if length <= 0 {
			continue
		}
		segmentNo := len(pieces) + 1
		pieces = append(pieces, RoadPiece{
			RegionIDs: []int64{regions[regionIndex].ID},
			Road: &core.Road{
				FeatureID:       segmentFeatureID(road.FeatureID, segmentNo),
				ParentFeatureID: road.FeatureID,
				SegmentNo:       segmentNo,
				Name:            road.Name,
				Area:            road.Area,
				RoadType:        road.RoadType,
				PointsJSON:      PointsJSON(piecePoints),
				LengthM:         math.Round(length*lengthScale*10) / 10,
				WidthM:          road.WidthM,
				AllowHalf:       road.AllowHalf,
				SortNo:          road.SortNo,
				BuildingName:    road.BuildingName,
				NameSource:      road.NameSource,
			},
		})
	}
	if len(pieces) <= 1 {
		// 退化回一段：不生成分段，整条道路直接归属该片区
		if len(pieces) == 1 {
			return pieces[0].RegionIDs, nil
		}
		return []int64{regions[nearestRegionIndex(regions, points, step)].ID}, nil
	}
	return nil, pieces
}

// regionArcSpan 某片区在一条道路上压到的里程区间（进入 → 离开）。
type regionArcSpan struct {
	has    bool
	minArc float64
	maxArc float64
}

func (s *regionArcSpan) extend(arc float64) {
	if !s.has {
		s.has = true
		s.minArc = arc
		s.maxArc = arc
		return
	}
	if arc < s.minArc {
		s.minArc = arc
	}
	if arc > s.maxArc {
		s.maxArc = arc
	}
}

// boundarySharedRegionIDs 找出沿道路大部分长度（≥ regionBoundaryRoadCoverage）都贴近其边界的片区。
// 片区边界多按道路边缘绘制，与道路中心线存在约 1 个地图单位的偏差，若道路全程（或绝大部分）
// 贴着同一组片区的公共边界延伸（如 6#成品仓库西路位于 C 区 / D 区交界），说明它是交界道路，
// 应整条同时归属这些片区，而不是被拆成多段。
func boundarySharedRegionIDs(regions []data.DistrictRegion, samples []polylineSample,
	total, tolerance float64) []int64 {
	if total <= 0 {
		return nil
	}
	ids := make([]int64, 0, 2)
	for _, region := range regions {
		covered := 0.0
		for index, sample := range samples {
			if index+1 >= len(samples) {
				break
			}
			if pointWithinRegion(sample.point, region.RegionPoints, tolerance) {
				covered += samples[index+1].arc - sample.arc
			}
		}
		if covered/total >= regionBoundaryRoadCoverage {
			ids = append(ids, region.ID)
		}
	}
	return ids
}

// polylineSample 道路中心线上的采样点及其沿线路程（地图坐标单位）。
type polylineSample struct {
	point [2]float64
	arc   float64
}

func samplePolyline(points [][2]float64, step float64) ([]polylineSample, float64) {
	samples := make([]polylineSample, 0, 64)
	cumulative := 0.0
	for index := 0; index+1 < len(points); index++ {
		a, b := points[index], points[index+1]
		length := math.Hypot(b[0]-a[0], b[1]-a[1])
		if length <= 0 {
			continue
		}
		pieces := 1
		if step > 0 {
			pieces = int(math.Round(length / step))
			if pieces < 1 {
				pieces = 1
			}
		}
		for k := 0; k < pieces; k++ {
			t := float64(k) / float64(pieces)
			samples = append(samples, polylineSample{
				point: [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t},
				arc:   cumulative + length*t,
			})
		}
		cumulative += length
	}
	if len(samples) == 0 {
		return samples, 0
	}
	last := points[len(points)-1]
	samples = append(samples, polylineSample{point: last, arc: cumulative})
	return samples, cumulative
}

// nearestArcOnPolyline 计算折线上距目标点最近的点的里程位置（沿线路程）与距离。
func nearestArcOnPolyline(points [][2]float64, target [2]float64) (float64, float64) {
	bestArc := 0.0
	bestDistance := math.MaxFloat64
	cumulative := 0.0
	for index := 0; index+1 < len(points); index++ {
		a, b := points[index], points[index+1]
		dx, dy := b[0]-a[0], b[1]-a[1]
		lengthSquared := dx*dx + dy*dy
		length := math.Sqrt(lengthSquared)
		t := 0.0
		if lengthSquared > 0 {
			t = ((target[0]-a[0])*dx + (target[1]-a[1])*dy) / lengthSquared
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
		}
		projectedX := a[0] + t*dx
		projectedY := a[1] + t*dy
		distance := math.Hypot(target[0]-projectedX, target[1]-projectedY)
		if distance < bestDistance {
			bestDistance = distance
			bestArc = cumulative + t*length
		}
		cumulative += length
	}
	return bestArc, bestDistance
}

// slicePolylineByArc 截取折线上 [startArc, endArc] 里程区间对应的子折线。
// 保留区间内原折线的顶点，并在切点处线性插值，保证打断后各段首尾相接、形状不变。
func slicePolylineByArc(points [][2]float64, startArc, endArc float64) [][2]float64 {
	if endArc <= startArc {
		return nil
	}
	out := make([][2]float64, 0, len(points)+2)
	cumulative := 0.0
	for index := 0; index+1 < len(points); index++ {
		a, b := points[index], points[index+1]
		length := math.Hypot(b[0]-a[0], b[1]-a[1])
		if length <= 0 {
			continue
		}
		segmentStart := cumulative
		segmentEnd := cumulative + length
		cumulative = segmentEnd
		if segmentEnd <= startArc || segmentStart >= endArc {
			continue
		}
		from := math.Max(startArc, segmentStart)
		to := math.Min(endArc, segmentEnd)
		t0 := (from - segmentStart) / length
		t1 := (to - segmentStart) / length
		appendDistinctPoint(&out, [2]float64{a[0] + (b[0]-a[0])*t0, a[1] + (b[1]-a[1])*t0})
		if t1 >= 1-1e-9 {
			appendDistinctPoint(&out, b)
		} else {
			appendDistinctPoint(&out, [2]float64{a[0] + (b[0]-a[0])*t1, a[1] + (b[1]-a[1])*t1})
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

func appendDistinctPoint(out *[][2]float64, point [2]float64) {
	if count := len(*out); count > 0 {
		last := (*out)[count-1]
		if math.Abs(last[0]-point[0]) < 1e-6 && math.Abs(last[1]-point[1]) < 1e-6 {
			return
		}
	}
	*out = append(*out, point)
}

func polylineLength(points [][2]float64) float64 {
	total := 0.0
	for index := 0; index+1 < len(points); index++ {
		total += math.Hypot(points[index+1][0]-points[index][0], points[index+1][1]-points[index][1])
	}
	return total
}

// segmentFeatureID 生成分段道路的 feature_id：原 id + "-" + 段序号（不超过字段长度 32）。
func segmentFeatureID(parent string, segmentNo int) string {
	suffix := "-" + strconv.Itoa(segmentNo)
	if len(parent)+len(suffix) > 32 {
		parent = parent[:32-len(suffix)]
	}
	return parent + suffix
}

func nearestRegionIndex(regions []data.DistrictRegion, points [][2]float64, step float64) int {
	bestIndex := -1
	bestDistance := math.MaxFloat64
	for index, region := range regions {
		distance := minDistanceToRegion(points, region.RegionPoints, step)
		if distance < bestDistance {
			bestDistance = distance
			bestIndex = index
		}
	}
	return bestIndex
}

func nearestValidRegionIndex(regions []data.DistrictRegion, valid []bool, point [2]float64) int {
	bestIndex := -1
	bestDistance := math.MaxFloat64
	for index, region := range regions {
		if !valid[index] {
			continue
		}
		distance := pointToRegionDistance(point, region.RegionPoints)
		if distance < bestDistance || (distance == bestDistance && (bestIndex < 0 || index < bestIndex)) {
			bestDistance = distance
			bestIndex = index
		}
	}
	if bestIndex < 0 {
		return 0
	}
	return bestIndex
}

// refreshDistrictRoads 地图更新后，按片区边界多边形与最新地图道路重算配置了边界的片区道路范围：
// 跨片区道路打断为多段并落库（名称不变）；沿边界道路 / 分段可同时归属相邻多个片区，未跨区道路保持原 id。
// 返回每个已更新片区的摘要（用于日志）；普通手工片区（无边界多边形）保持原有勾选范围不变。
func (s *MapSnapshotService) refreshDistrictRoads(ctx context.Context, ex data.Ex,
	roads []*core.Road, viewW int, now time.Time) ([]string, error) {
	regions, err := data.ListDistrictRegions(ctx, ex)
	if err != nil || len(regions) == 0 {
		return nil, err
	}
	plan := PlanDistrictRoads(regions, roads, viewW)

	keep := make(map[string]bool, len(plan.Pieces))
	for _, piece := range plan.Pieces {
		if err := data.UpsertRoad(ctx, ex, piece.Road); err != nil {
			return nil, err
		}
		keep[piece.Road.FeatureID] = true
	}
	if err := data.CleanupRoadSegments(ctx, ex, keep); err != nil {
		return nil, err
	}

	summary := make([]string, 0, len(regions)+1)
	for _, region := range regions {
		matched := plan.Assignments[region.ID]
		if len(matched) == 0 {
			log.Printf("片区「%s」按最新地图未匹配到道路，保留原道路范围", region.Name)
			continue
		}
		if err := data.ReplaceDistrictRoads(ctx, ex, region.ID, matched, now); err != nil {
			return nil, err
		}
		summary = append(summary, region.Name+" "+strconv.Itoa(len(matched))+" 段")
	}
	if plan.SplitRoads > 0 {
		summary = append(summary, "跨片区道路打断 "+strconv.Itoa(plan.SplitRoads)+" 条为 "+strconv.Itoa(len(plan.Pieces))+" 段")
	}
	return summary, nil
}

// insideLengthWithinRegion 计算折线落在片区边界内（含边界容差带）的总长度。
func insideLengthWithinRegion(points, region [][2]float64, tolerance, step float64) float64 {
	total := 0.0
	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		dx, dy := b[0]-a[0], b[1]-a[1]
		length := math.Hypot(dx, dy)
		if length <= 0 {
			continue
		}
		pieces := int(math.Ceil(length / step))
		if pieces < 1 {
			pieces = 1
		}
		piece := length / float64(pieces)
		for pieceIndex := 0; pieceIndex < pieces; pieceIndex++ {
			t := (float64(pieceIndex) + 0.5) / float64(pieces)
			sample := [2]float64{a[0] + dx*t, a[1] + dy*t}
			if pointWithinRegion(sample, region, tolerance) {
				total += piece
			}
		}
	}
	return total
}

// minDistanceToRegion 折线到片区多边形的最小距离（采样点到多边形边界 / 内部）。
func minDistanceToRegion(points, region [][2]float64, step float64) float64 {
	best := math.MaxFloat64
	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		dx, dy := b[0]-a[0], b[1]-a[1]
		length := math.Hypot(dx, dy)
		pieces := 1
		if length > 0 && step > 0 {
			pieces = int(math.Ceil(length / step))
			if pieces < 1 {
				pieces = 1
			}
		}
		for pieceIndex := 0; pieceIndex <= pieces; pieceIndex++ {
			t := 0.0
			if pieces > 0 {
				t = float64(pieceIndex) / float64(pieces)
			}
			sample := [2]float64{a[0] + dx*t, a[1] + dy*t}
			distance := pointToRegionDistance(sample, region)
			if distance < best {
				best = distance
			}
		}
	}
	return best
}

// pointToRegionDistance 点到多边形的最小距离，点在多边形内返回 0。
func pointToRegionDistance(point [2]float64, region [][2]float64) float64 {
	if len(region) < 3 || pointInPolygon(point, region) {
		return 0
	}
	best := math.MaxFloat64
	count := len(region)
	for i := 0; i < count; i++ {
		distance := distancePointToSegment(point, region[i], region[(i+1)%count])
		if distance < best {
			best = distance
		}
	}
	return best
}

// pointWithinRegion 点是否位于多边形内或距边界 tolerance 以内。
func pointWithinRegion(point [2]float64, region [][2]float64, tolerance float64) bool {
	if pointInPolygon(point, region) {
		return true
	}
	if tolerance <= 0 {
		return false
	}
	count := len(region)
	for i := 0; i < count; i++ {
		if distancePointToSegment(point, region[i], region[(i+1)%count]) <= tolerance {
			return true
		}
	}
	return false
}

// pointInPolygon 射线法判断点是否在多边形内部（边界点按内部处理由容差覆盖）。
func pointInPolygon(point [2]float64, polygon [][2]float64) bool {
	inside := false
	x, y := point[0], point[1]
	count := len(polygon)
	for i, j := 0, count-1; i < count; j, i = i, i+1 {
		xi, yi := polygon[i][0], polygon[i][1]
		xj, yj := polygon[j][0], polygon[j][1]
		if (yi > y) != (yj > y) {
			crossX := (xj-xi)*(y-yi)/(yj-yi) + xi
			if x < crossX {
				inside = !inside
			}
		}
	}
	return inside
}

// distancePointToSegment 点到线段的欧氏距离。
func distancePointToSegment(point, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	lengthSquared := dx*dx + dy*dy
	if lengthSquared == 0 {
		return math.Hypot(point[0]-a[0], point[1]-a[1])
	}
	t := ((point[0]-a[0])*dx + (point[1]-a[1])*dy) / lengthSquared
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	projectedX := a[0] + t*dx
	projectedY := a[1] + t*dy
	return math.Hypot(point[0]-projectedX, point[1]-projectedY)
}
