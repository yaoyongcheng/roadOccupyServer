package svc

import (
	"math"
	"sort"
	"strings"

	"roadoccupy.local/server/internal/core"
)

// 场内道路里有一批源系统只画了几何、没给路名注记的线段，名字落成「场内道路 4525」。
//
// 这类名字对现场毫无意义：卡片标题、地图标签、单据详情都只显示「场内道路 4525」。
// 这里按空间关系把它们绑到最近的建筑上，命名沿用源系统已有的范式
// 「建筑名 + 方位 + 路」（如「5#结构件库南路」），让每段路都能对应到一栋具体的楼；
// 附近确实没有可绑定的建筑时保留原兜底名，不做臆造。
const (
	roadFallbackPrefix = "场内道路"
	// 阈值按 400 宽的视口标定，其它视口宽度等比换算
	roadNameViewWidth  = 400.0
	roadBindMaxAvgDist = 9.0
	roadBindSampleStep = 2.0
	roadBindMaxSamples = 200
	buildingMinSide    = 3.5
	buildingMinArea    = 12.0
	maxBindCandidates  = 3
	nameSourceSource   = "source"
	nameSourceBuilding = "building"
	nameSourceFallback = "fallback"
)

// IsFallbackRoadName 判断路名是不是「场内道路 N」这类未绑定建筑的兜底名。
func IsFallbackRoadName(name string) bool {
	return strings.HasPrefix(strings.TrimSpace(name), roadFallbackPrefix)
}

// BindFallbackRoadNames 就地把兜底路名改成「最近建筑 + 方位 + 路」，返回改写的条数。
//
// roads 里的 PointsJSON 是投影后的视口坐标，parcels 也必须是同一套坐标
// （Project 刚算完的 / 快照里读出来的都可以）。带源系统路名的道路只登记占用名，
// 不改名 —— 那些名字是现场真实注记，优先级高于空间推断。
func BindFallbackRoadNames(roads []*core.Road, parcels []*Parcel, viewW int) int {
	if len(roads) == 0 || len(parcels) == 0 {
		return 0
	}
	scale := 1.0
	if viewW > 0 {
		scale = float64(viewW) / roadNameViewWidth
	}
	buildings := buildingCandidates(parcels, scale)
	if len(buildings) == 0 {
		return 0
	}
	maxAvg := roadBindMaxAvgDist * scale

	// 已占用的名字：源系统路名 + 前面已绑定过的，用于避免撞名
	used := make(map[string][][][2]float64, len(roads))
	for _, road := range roads {
		name := strings.TrimSpace(road.Name)
		if name == "" || IsFallbackRoadName(name) {
			continue
		}
		used[name] = append(used[name], ParseJSONPoints(road.PointsJSON))
	}

	changed := 0
	for _, road := range roads {
		if !IsFallbackRoadName(road.Name) {
			if strings.TrimSpace(road.Name) != "" {
				road.NameSource = nameSourceSource
			}
			continue
		}
		road.NameSource = nameSourceFallback
		line := ParseJSONPoints(road.PointsJSON)
		if len(line) < 2 {
			continue
		}
		samples := sampleRoadPoints(line)
		ranked := rankBuildings(buildings, samples)
		for _, candidate := range ranked {
			if candidate.avg > maxAvg {
				break // 已按平均距离升序，后面的只会更远
			}
			name := buildingRoadName(candidate.name, buildingDirection(candidate.box, samples))
			if occupiedByOther(used[name], line) {
				continue
			}
			road.Name = name
			road.BuildingName = candidate.name
			road.NameSource = nameSourceBuilding
			used[name] = append(used[name], line)
			changed++
			break
		}
	}
	return changed
}

// buildingRoadName 拼一条路名：源系统既有路名都是「建筑名 + 单字方位 + 路」。
func buildingRoadName(building, direction string) string {
	return building + direction + "路"
}

// buildingDirection 判断这条路整体落在建筑的哪一侧。
//
// 不用「最近的那一个点」判方位：长路只有一头蹭到楼时，最近点会落在路的末端，
// 把整条路判成反方向（例如一条贯穿南北的通道被判成「南路」）。这里改成让道路的
// 每个采样点投票（相对建筑包围盒在左/右/上/下），取多数；全落在框内时才退回
// 用中心方向。视口整体逆时针转过 rotateDeg，判定前先把 dx/dy 反旋回米制坐标。
func buildingDirection(box [6]float64, samples [][2]float64) string {
	maxX := box[0] + box[2]
	maxY := box[1] + box[3]
	var west, east, north, south int
	for _, pt := range samples {
		switch {
		case pt[0] < box[0]:
			west++
		case pt[0] > maxX:
			east++
		case pt[1] < box[1]:
			north++
		case pt[1] > maxY:
			south++
		}
	}
	best, dir := west, "西"
	for _, item := range []struct {
		count int
		name  string
	}{{east, "东"}, {north, "北"}, {south, "南"}} {
		if item.count > best {
			best, dir = item.count, item.name
		}
	}
	if best > 0 {
		return dir
	}
	// 整条路都压在建筑框里：按中心方向退而求其次
	cx, cy := samples[0][0], samples[0][1]
	for _, pt := range samples[1:] {
		cx += pt[0]
		cy += pt[1]
	}
	n := float64(len(samples))
	return geographicDirection((cx/n)-box[4], (cy/n)-box[5])
}

// geographicDirection 视口 dx/dy → 东/西/南/北（先反旋回米制坐标：u 向东、v 向南）。
func geographicDirection(dx, dy float64) string {
	rad := toRadians(rotateDeg)
	cos, sin := math.Cos(rad), math.Sin(rad)
	u := dx*cos - dy*sin
	v := dx*sin + dy*cos
	if math.Abs(u) >= math.Abs(v) {
		if u >= 0 {
			return "东"
		}
		return "西"
	}
	if v >= 0 {
		return "南"
	}
	return "北"
}

type buildingCandidate struct {
	name  string
	box   [6]float64
	polys [][][2]float64
	avg   float64
}

// buildingCandidates 参与绑定的建筑：有名字、不是「区块」这类泛化地块、单块尺寸够大。
//
// 源系统把一栋楼拆成很多个面，而且同名块可能分布在完全不同的位置（同名重复使用），
// 因此不按名字聚合 —— 只把「bbox 完全重复」的块去重，其余各块独立参与距离比较，
// 最终由「离这条路最近的块」决定名字里的方位。
func buildingCandidates(parcels []*Parcel, scale float64) []*buildingCandidate {
	minSide := buildingMinSide * scale
	minArea := buildingMinArea * scale * scale
	out := make([]*buildingCandidate, 0, len(parcels))
	seen := make(map[string]struct{}, len(parcels))
	for _, parcel := range parcels {
		name := strings.Join(strings.Fields(parcel.Name), "")
		if name == "" || strings.HasPrefix(name, "区块") || len(parcel.Projected) < 3 {
			continue
		}
		box := boxOf(parcel.Projected)
		if box[2] < minSide || box[3] < minSide || box[2]*box[3] < minArea {
			continue
		}
		// 快照里同一块面会重复出现好几次，重复计权会让平均距离失真
		key := name + "|" + itoa(int(box[0]*4)) + "," + itoa(int(box[1]*4)) + "," + itoa(int(box[2]*4)) + "," + itoa(int(box[3]*4))
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, &buildingCandidate{
			name:  name,
			box:   box,
			polys: [][][2]float64{parcel.Projected},
		})
	}
	return out
}

// rankBuildings 按「整条路到该建筑的平均距离」升序：取平均而不是最小，
// 免得一条贯穿场地的长路因为某一头蹭到楼就被整条改名。
// 建筑是多个面时，点到整栋楼的距离取到各面的最小值。
func rankBuildings(buildings []*buildingCandidate, samples [][2]float64) []*buildingCandidate {
	ranked := make([]*buildingCandidate, 0, len(buildings))
	for _, building := range buildings {
		sum := 0.0
		for _, pt := range samples {
			dist := math.MaxFloat64
			for _, poly := range building.polys {
				if d := polygonDistance(poly, pt[0], pt[1]); d < dist {
					dist = d
				}
			}
			sum += dist
		}
		ranked = append(ranked, &buildingCandidate{
			name:  building.name,
			box:   building.box,
			polys: building.polys,
			avg:   sum / float64(len(samples)),
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].avg < ranked[j].avg })
	if len(ranked) > maxBindCandidates {
		ranked = ranked[:maxBindCandidates]
	}
	return ranked
}

// polygonDistance 点到面：面内为 0，面外取到边界的距离。
func polygonDistance(pts [][2]float64, x, y float64) float64 {
	if contains(pts, x, y) {
		return 0
	}
	return edgeDistance(pts, x, y)
}

// sampleRoadPoints 沿折线按固定步长取点：道路上每个位置都要参与平均，不能只取中点。
func sampleRoadPoints(pts [][2]float64) [][2]float64 {
	out := make([][2]float64, 0, roadBindMaxSamples)
	for i := 1; i < len(pts); i++ {
		ax, ay := pts[i-1][0], pts[i-1][1]
		bx, by := pts[i][0], pts[i][1]
		segLen := math.Hypot(bx-ax, by-ay)
		steps := int(math.Round(segLen / roadBindSampleStep))
		if steps < 1 {
			steps = 1
		}
		for k := 0; k < steps; k++ {
			if len(out) >= roadBindMaxSamples {
				return out
			}
			ratio := float64(k) / float64(steps)
			out = append(out, [2]float64{ax + (bx-ax)*ratio, ay + (by-ay)*ratio})
		}
	}
	last := pts[len(pts)-1]
	if len(out) < roadBindMaxSamples {
		out = append(out, last)
	}
	return out
}

// occupiedByOther 名字被占用时，只有「同一条路被重复画了一遍」才允许撞名
// （源系统里确实有完全重合的两条线段），否则换下一栋建筑。
func occupiedByOther(existing [][][2]float64, line [][2]float64) bool {
	for _, other := range existing {
		if !sameShape(other, line) {
			return true
		}
	}
	return false
}

// sameShape 判断两条线是否基本重合（允许方向相反、端点有测量误差）。
func sameShape(a, b [][2]float64) bool {
	if len(a) < 2 || len(b) < 2 {
		return false
	}
	lenA, lenB := planarLength(a), planarLength(b)
	if math.Abs(lenA-lenB) > math.Max(3, 0.25*math.Min(lenA, lenB)) {
		return false
	}
	const tolerance = 2.0
	sameEnds := math.Hypot(a[0][0]-b[0][0], a[0][1]-b[0][1]) <= tolerance &&
		math.Hypot(a[len(a)-1][0]-b[len(b)-1][0], a[len(a)-1][1]-b[len(b)-1][1]) <= tolerance
	reversedEnds := math.Hypot(a[0][0]-b[len(b)-1][0], a[0][1]-b[len(b)-1][1]) <= tolerance &&
		math.Hypot(a[len(a)-1][0]-b[0][0], a[len(a)-1][1]-b[0][1]) <= tolerance
	return sameEnds || reversedEnds
}

// planarLength 视口坐标下的折线长度（视口已是等比平面坐标，
// 不能直接复用按经纬度换算的 lineLength）。
func planarLength(pts [][2]float64) float64 {
	sum := 0.0
	for i := 1; i < len(pts); i++ {
		sum += math.Hypot(pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1])
	}
	return sum
}
