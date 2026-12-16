package svc

import (
	"math"
	"sort"
	"strconv"

	"roadoccupy.local/server/internal/core"
)

// 源系统「道路名称」注记点（point_type=0）与路线（polylines）是两套独立数据：
// 标注只是画在路上的文字点，没有外键绑定到具体路线。用户更新道路划分后，一条
// 有名字的路经常被拆成好几段 polyline（例如「5#储能电芯车间 北路」被拆成 4 段）。
//
// 这里按注记点 + 几何连续性还原命名：
//  1. 离注记很近的路线先拿到「种子路名」（强关联，距离 ≤ labelStrongPx）；
//  2. 端点重合且方向基本延续（折角 ≤ roadJoinMaxTurnDeg）的路线并成同一条路，
//     沿这条连续道路把种子路名传给相邻段；两段各自已有不同种子路名时在路口断开；
//  3. 没有种子路名的路段，用尚未使用的注记按就近（先）或沿路线延长线对齐（后）补名；
//  4. 同名多段按用户约定「从右到左、从上到下」编号，依次为 路名1、路名2 ……
//  5. 实在没有可用注记的路段保持「场内道路 N」兜底，交给 BindFallbackRoadNames。
//
// 视口坐标沿用 Project 的 400 宽投影（rotateDeg 不变），所有阈值都按视图 px 标定。
const (
	labelStrongPx        = 8.0  // 注记点到路线距离 ≤ 8px 视为「压在路上」的强种子
	roadDupTolPx         = 1.5  // 判断重复描线 / 端点重合的容差
	roadDupCoverRatio    = 0.8  // 一条线 ≥80% 采样点落在另一条线上视为重复线
	roadJoinTolPx        = 1.5  // 端点相接容差
	roadTangentDistPx    = 3.0  // 取端点切向时沿折线回退的距离
	roadJoinMaxTurnDeg   = 8.0  // 允许的延续转角（180° 为完全直线）
	roadExtendPerpPx     = 2.5  // 延长线对齐：注记到延长线的垂距上限
	roadExtendMaxGapPx   = 80.0 // 延长线对齐：注记超出端点的最大距离
	roadNumberXTiePx     = 8.0  // 编号排序：代表点 x 相差 ≤ 8px 视为同一列，改按从上到下
	roadSampleStepPx     = 1.0  // 沿折线采样步长
	roadFallbackNameSeed = "场内道路 "
)

// sourceLabel 是投影到视口坐标后的源系统道路名称注记点。
type sourceLabel struct {
	ID   int64
	Name string
	X, Y float64
}

type namedLine struct {
	roadIdx   int
	id        int64
	pts       [][2]float64
	length    float64
	samples   [][2]float64
	mid       [2]float64
	dup       bool
	ends      [2]lineEnd
	seed      string
	seedLabel int
	seedDist  float64
	baseName  string
	finalName string
}

type lineEnd struct {
	pt  [2]float64
	dir [2]float64 // 从端点指向路线外侧的单位方向
}

type linePair struct {
	i, j  int
	a, b  int // 端点下标（0 起点 / 1 终点）
	angle float64
}

// AssignRoadNames 按源系统道路名称注记给roads重命名，返回与 roads 等长的路名数组。
// 返回空串表示该段没有可用注记，调用方保留兜底名（再由 BindFallbackRoadNames 处理）。
// matchPx 为源系统 labelMatchDegree 对应的视口像素距离（注记与路线的弱匹配上限）。
func AssignRoadNames(roads []*core.Road, geoms [][][2]float64, labels []sourceLabel, matchPx float64) []string {
	out := make([]string, len(roads))
	if len(roads) == 0 || len(geoms) != len(roads) || len(labels) == 0 {
		return out
	}
	lines := make([]*namedLine, len(roads))
	for i := range roads {
		if len(geoms[i]) < 2 {
			continue
		}
		line := &namedLine{
			roadIdx:   i,
			id:        parseSourceID(roads[i].FeatureID),
			pts:       geoms[i],
			length:    planarLength(geoms[i]),
			mid:       arcMidpoint(geoms[i]),
			seedLabel: -1,
			seedDist:  math.MaxFloat64,
		}
		line.samples = sampleLinePoints(geoms[i], roadSampleStepPx, 400)
		line.ends = lineEnds(geoms[i])
		lines[i] = line
	}

	// 1) 重复描线：一条线几乎整段压在另一条更长的线上（源系统里确实存在这种重复线段），
	//    单独成为一段路，不参与连续性合并，避免被并进同一条路的编号里。
	for _, a := range lines {
		if a == nil || len(a.samples) == 0 {
			continue
		}
		for _, b := range lines {
			if b == nil || a == b || b.length <= a.length*1.05 {
				continue
			}
			hit := 0
			for _, pt := range a.samples {
				if pointToPolylineDist(pt[0], pt[1], b.pts) <= roadDupTolPx {
					hit++
				}
			}
			if float64(hit)/float64(len(a.samples)) >= roadDupCoverRatio {
				a.dup = true
				break
			}
		}
	}

	// 2) 注记 → 最近路线；近到压在线上的注记成为强种子路名。
	for idx := range labels {
		label := labels[idx]
		nearest, best := -1, math.MaxFloat64
		for i, line := range lines {
			if line == nil {
				continue
			}
			dist := pointToPolylineDist(label.X, label.Y, line.pts)
			if dist < best {
				best = dist
				nearest = i
			}
		}
		if nearest < 0 {
			continue
		}
		line := lines[nearest]
		if !line.dup && best <= labelStrongPx && (line.seed == "" || best < line.seedDist) {
			line.seed = label.Name
			line.seedLabel = idx
			line.seedDist = best
		}
	}
	usedLabel := make([]bool, len(labels))
	for _, line := range lines {
		if line != nil && line.seedLabel >= 0 {
			usedLabel[line.seedLabel] = true
		}
	}

	// 3) 端点相接且方向延续的路线并成一条连续道路（两段已有不同种子路名时不并）。
	usedEnd := make([][2]bool, len(lines))
	cands := make([]linePair, 0, 64)
	for i := 0; i < len(lines); i++ {
		if lines[i] == nil || lines[i].dup {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if lines[j] == nil || lines[j].dup {
				continue
			}
			for a := 0; a < 2; a++ {
				for b := 0; b < 2; b++ {
					ea, eb := lines[i].ends[a], lines[j].ends[b]
					if math.Hypot(ea.pt[0]-eb.pt[0], ea.pt[1]-eb.pt[1]) > roadJoinTolPx {
						continue
					}
					dot := math.Max(-1, math.Min(1, ea.dir[0]*eb.dir[0]+ea.dir[1]*eb.dir[1]))
					angle := math.Acos(dot) * 180 / math.Pi
					if angle >= 180-roadJoinMaxTurnDeg {
						cands = append(cands, linePair{i: i, j: j, a: a, b: b, angle: angle})
					}
				}
			}
		}
	}
	sort.SliceStable(cands, func(x, y int) bool {
		if cands[x].angle != cands[y].angle {
			return cands[x].angle > cands[y].angle
		}
		if lines[cands[x].i].id != lines[cands[y].i].id {
			return lines[cands[x].i].id < lines[cands[y].i].id
		}
		return lines[cands[x].j].id < lines[cands[y].j].id
	})

	parent := make([]int, len(lines))
	compSeed := make([]string, len(lines))
	for i := range lines {
		parent[i] = i
		if lines[i] != nil {
			compSeed[i] = lines[i].seed
		}
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for _, c := range cands {
		if usedEnd[c.i][c.a] || usedEnd[c.j][c.b] {
			continue
		}
		ri, rj := find(c.i), find(c.j)
		if ri == rj {
			continue
		}
		if compSeed[ri] != "" && compSeed[rj] != "" && compSeed[ri] != compSeed[rj] {
			continue // 路口两侧各自有不同路名，不跨路口合并
		}
		parent[rj] = ri
		if compSeed[ri] == "" {
			compSeed[ri] = compSeed[rj]
		}
		usedEnd[c.i][c.a] = true
		usedEnd[c.j][c.b] = true
	}

	components := make(map[int][]int)
	for i, line := range lines {
		if line == nil {
			continue
		}
		root := find(i)
		components[root] = append(components[root], i)
		line.baseName = compSeed[root]
	}
	roots := make([]int, 0, len(components))
	for root := range components {
		roots = append(roots, root)
	}
	sort.Slice(roots, func(i, j int) bool {
		return lines[components[roots[i]][0]].id < lines[components[roots[j]][0]].id
	})

	// 4) 没种子的连通段：先用尚未使用的注记按最近距离补名（注记的最近路线须在本段内）。
	for _, root := range roots {
		if compSeed[root] != "" {
			continue
		}
		members := make(map[int]bool, len(components[root]))
		for _, m := range components[root] {
			members[m] = true
		}
		bestLabel := -1
		bestDist := math.MaxFloat64
		for idx, label := range labels {
			if usedLabel[idx] {
				continue
			}
			nearest := nearestLine(lines, label)
			if nearest < 0 || !members[nearest] {
				continue
			}
			dist := pointToPolylineDist(label.X, label.Y, lines[nearest].pts)
			if dist <= matchPx && (bestLabel < 0 || dist < bestDist) {
				bestLabel = idx
				bestDist = dist
			}
		}
		if bestLabel >= 0 {
			compSeed[root] = labels[bestLabel].Name
			usedLabel[bestLabel] = true
		}
	}

	// 5) 仍未命名的连通段：按路线端点延长线对齐补名（注记没压在线上、而是顺着路的方向放在延长线上，
	//    例如「5#PACK车间 西路」写在路尾一截之外；只接受垂距很小、超出端点不远的注记）。
	for _, root := range roots {
		if compSeed[root] != "" {
			continue
		}
		bestLabel := -1
		bestScore := math.MaxFloat64
		for idx, label := range labels {
			if usedLabel[idx] {
				continue
			}
			for _, m := range components[root] {
				if score, ok := extensionAlignScore(lines[m], label); ok && score < bestScore {
					bestScore = score
					bestLabel = idx
				}
			}
		}
		if bestLabel >= 0 {
			compSeed[root] = labels[bestLabel].Name
			usedLabel[bestLabel] = true
		}
	}

	for root, members := range components {
		for _, m := range members {
			lines[m].baseName = compSeed[root]
		}
	}

	// 6) 同名多段编号：从右到左、从上到下。代表点取路线弧长中点；
	//    x 落在同一列（相差不超过 roadNumberXTiePx）的段改按 y 从小到大（从上到下）。
	groups := make(map[string][]int)
	for i, line := range lines {
		if line == nil || line.baseName == "" {
			continue
		}
		groups[line.baseName] = append(groups[line.baseName], i)
	}
	groupNames := make([]string, 0, len(groups))
	for name := range groups {
		groupNames = append(groupNames, name)
	}
	sort.Strings(groupNames)
	for _, name := range groupNames {
		members := groups[name]
		if len(members) == 1 {
			lines[members[0]].finalName = name
			continue
		}
		sort.SliceStable(members, func(a, b int) bool {
			return lines[members[a]].mid[0] > lines[members[b]].mid[0]
		})
		chunks := make([][]int, 0, 4)
		cur := []int{members[0]}
		for k := 1; k < len(members); k++ {
			if lines[cur[0]].mid[0]-lines[members[k]].mid[0] > roadNumberXTiePx {
				chunks = append(chunks, cur)
				cur = []int{members[k]}
			} else {
				cur = append(cur, members[k])
			}
		}
		chunks = append(chunks, cur)
		rank := 1
		for _, chunk := range chunks {
			sort.SliceStable(chunk, func(a, b int) bool {
				return lines[chunk[a]].mid[1] < lines[chunk[b]].mid[1]
			})
			for _, idx := range chunk {
				lines[idx].finalName = name + strconv.Itoa(rank)
				rank++
			}
		}
	}

	for i, line := range lines {
		if line != nil {
			out[i] = line.finalName
		}
	}
	return out
}

func nearestLine(lines []*namedLine, label sourceLabel) int {
	nearest, best := -1, math.MaxFloat64
	for i, line := range lines {
		if line == nil {
			continue
		}
		dist := pointToPolylineDist(label.X, label.Y, line.pts)
		if dist < best {
			best = dist
			nearest = i
		}
	}
	return nearest
}

// extensionAlignScore 注记落在路线某端延长线外侧且几乎共线时返回一个越小越优的分数。
func extensionAlignScore(line *namedLine, label sourceLabel) (float64, bool) {
	n := len(line.pts)
	if n < 2 {
		return 0, false
	}
	best := math.MaxFloat64
	found := false
	for _, end := range []int{0, n - 1} {
		edge := 1
		if end == n-1 {
			edge = n - 2
		}
		ex, ey := line.pts[end][0], line.pts[end][1]
		ix, iy := line.pts[edge][0], line.pts[edge][1]
		// 若端点处只是折线的一小段，取向内 roadTangentDistPx 处的点求方向更稳。
		if n > 2 {
			if inner, ok := pointAtArcFromEnd(line.pts, end == 0, roadTangentDistPx); ok {
				ix, iy = inner[0], inner[1]
			}
		}
		dx, dy := ix-ex, iy-ey
		dlen := math.Hypot(dx, dy)
		if dlen == 0 {
			continue
		}
		// 外向单位向量指向路线外侧（从端点继续往外走的方向）。
		ox, oy := -dx/dlen, -dy/dlen
		vx, vy := label.X-ex, label.Y-ey
		along := vx*ox + vy*oy
		if along <= 0 || along > roadExtendMaxGapPx {
			continue
		}
		perp := math.Abs(vx*oy - vy*ox)
		if perp > roadExtendPerpPx {
			continue
		}
		score := perp*5 + along*0.05
		if score < best {
			best = score
			found = true
		}
	}
	return best, found
}

func lineEnds(pts [][2]float64) [2]lineEnd {
	var ends [2]lineEnd
	n := len(pts)
	ends[0].pt = pts[0]
	ends[1].pt = pts[n-1]
	outDir := func(endpoint, inner [2]float64) [2]float64 {
		dx, dy := endpoint[0]-inner[0], endpoint[1]-inner[1]
		d := math.Hypot(dx, dy)
		if d == 0 {
			return [2]float64{0, 0}
		}
		return [2]float64{dx / d, dy / d}
	}
	innerStart := pts[1]
	if p, ok := pointAtArcFromEnd(pts, true, roadTangentDistPx); ok {
		innerStart = p
	}
	innerEnd := pts[n-2]
	if p, ok := pointAtArcFromEnd(pts, false, roadTangentDistPx); ok {
		innerEnd = p
	}
	ends[0].dir = outDir(pts[0], innerStart)
	ends[1].dir = outDir(pts[n-1], innerEnd)
	return ends
}

// pointAtArcFromEnd 从路线起点（fromStart=true）或终点出发，沿折线走 distance 像素后的点。
func pointAtArcFromEnd(pts [][2]float64, fromStart bool, distance float64) ([2]float64, bool) {
	n := len(pts)
	if n < 2 {
		return [2]float64{}, false
	}
	idx := 0
	step := 1
	if !fromStart {
		idx = n - 1
		step = -1
	}
	origin := pts[idx]
	acc := 0.0
	prev := origin
	for {
		nextIdx := idx + step
		if nextIdx < 0 || nextIdx >= n {
			return [2]float64{}, false
		}
		next := pts[nextIdx]
		d := math.Hypot(next[0]-prev[0], next[1]-prev[1])
		if acc+d >= distance {
			need := distance - acc
			if d == 0 {
				return next, true
			}
			t := need / d
			return [2]float64{prev[0] + (next[0]-prev[0])*t, prev[1] + (next[1]-prev[1])*t}, true
		}
		acc += d
		prev = next
		idx = nextIdx
	}
}

func sampleLinePoints(pts [][2]float64, step float64, maxPoints int) [][2]float64 {
	out := make([][2]float64, 0, 64)
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		segLen := math.Hypot(b[0]-a[0], b[1]-a[1])
		steps := int(math.Ceil(segLen / step))
		if steps < 1 {
			steps = 1
		}
		for k := 0; k < steps; k++ {
			if len(out) >= maxPoints {
				return out
			}
			t := float64(k) / float64(steps)
			out = append(out, [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t})
		}
	}
	if len(out) < maxPoints {
		out = append(out, pts[len(pts)-1])
	}
	return out
}

func arcMidpoint(pts [][2]float64) [2]float64 {
	total := planarLength(pts)
	if total <= 0 {
		return pts[len(pts)/2]
	}
	half := total / 2
	acc := 0.0
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		d := math.Hypot(b[0]-a[0], b[1]-a[1])
		if acc+d >= half && d > 0 {
			t := (half - acc) / d
			return [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
		}
		acc += d
	}
	return pts[len(pts)-1]
}

func pointToPolylineDist(x, y float64, pts [][2]float64) float64 {
	best := math.MaxFloat64
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		dx, dy := b[0]-a[0], b[1]-a[1]
		len2 := dx*dx + dy*dy
		t := 0.0
		if len2 > 0 {
			t = math.Max(0, math.Min(1, ((x-a[0])*dx+(y-a[1])*dy)/len2))
		}
		best = math.Min(best, math.Hypot(x-(a[0]+t*dx), y-(a[1]+t*dy)))
	}
	return best
}
