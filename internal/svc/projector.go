package svc

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"roadoccupy.local/server/internal/core"
)

// 源系统地图投影器：把 GCJ-02 经纬度的地块 / 路线 / 点位投影成 400 宽的平面视口。
// 与 Java 侧 MapProjector 逐行对应，输出（含底图 SVG 与要素数值）保持可比。

const (
	ViewW      = 400.0
	viewAspect = 1.3
	viewPad    = 0.03
	rotateDeg  = 26.0
	LabelSize  = 7.6
	LabelColor = "#3FA5C6"
	LabelFont  = "-apple-system,BlinkMacSystemFont,'PingFang SC','Microsoft YaHei',sans-serif"

	labelMatchDegree = 0.0006
	minRoadMeters    = 8.0
)

type Parcel struct {
	SourceID  int64
	Name      string
	Source    string
	Projected [][2]float64
	ZIndex    int
	Fill      string
	Frame     string
	FrameW    float64
}

type MapLabel struct {
	Name string
	X    float64
	Y    float64
	W    float64
	H    float64
}

type SourcePoint struct {
	SourceID int64
	Name     string
	Type     int
	Lng      float64
	Lat      float64
	PX       float64
	PY       float64
}

type LineShape struct {
	ID    int64
	Name  string
	Width int
	Color string
	Pts   [][2]float64
}

type Projection struct {
	ViewW        int
	ViewH        int
	SVG          string
	Roads        []*core.Road
	Parcels      []*Parcel
	Points       []*SourcePoint
	Labels       []MapLabel
	PolygonCount int
	LineCount    int
	PointCount   int
}

type projector struct {
	centerLng float64
	centerLat float64
	cosLat    float64
	cosRot    float64
	sinRot    float64
	scale     float64
	minU      float64
	minV      float64
}

// view 经纬度 → 视口坐标；换算成米后绕厂区中心逆时针转过 rotateDeg。
func (p *projector) view(lng, lat float64) (float64, float64) {
	u, v := metersOf(lng, lat, p.centerLng, p.centerLat, p.cosLat, p.cosRot, p.sinRot)
	return (u - p.minU) * p.scale, (v - p.minV) * p.scale
}

// metersOf 经纬度 → 以厂区中心为原点的米制坐标（v 向下），再逆时针旋转。
func metersOf(lng, lat, centerLng, centerLat, cosLat, cosRot, sinRot float64) (float64, float64) {
	u := (lng - centerLng) * cosLat * metersPerLng
	v := (centerLat - lat) * metersPerLat
	return u*cosRot + v*sinRot, -u*sinRot + v*cosRot
}

// Project 对应 MapProjector.project。
func Project(raw *RawMap) (*Projection, error) {
	parcels := make([]*Parcel, 0, len(raw.Polygons))
	for _, node := range raw.Polygons {
		source := jsonText(node, "pg_position", "")
		pts := ParsePoints(source)
		if len(pts) < 3 {
			continue
		}
		fill := hexOr(jsonText(node, "pg_color", ""), "")
		if fill == "" || fill == "#FFFFFF" {
			fill = "none"
		}
		frameWidth := jsonFloat(node, "pg_frame_width", 1) * 0.55
		if frameWidth < 0.7 {
			frameWidth = 0.7
		}
		parcels = append(parcels, &Parcel{
			SourceID:  jsonLong(node, "id"),
			Name:      jsonText(node, "polygon_name", ""),
			Source:    source,
			ZIndex:    jsonInt(node, "z_index", 0),
			Fill:      fill,
			Frame:     borderOf(fill, jsonText(node, "pg_frame_color", "")),
			FrameW:    frameWidth,
			Projected: pts,
		})
	}

	lines := make([]*LineShape, 0, len(raw.Polylines))
	lineSources := make([]string, 0, len(raw.Polylines))
	for _, node := range raw.Polylines {
		source := jsonText(node, "line_position", "")
		pts := ParsePoints(source)
		if len(pts) < 2 {
			continue
		}
		color := jsonText(node, "line_color", "")
		lines = append(lines, &LineShape{
			ID:    jsonLong(node, "id"),
			Name:  strings.TrimSpace(jsonText(node, "line_name", "")),
			Width: jsonInt(node, "line_width", 3),
			Color: hexOr(color, "#9AE59D"),
			Pts:   pts,
		})
		lineSources = append(lineSources, source)
	}

	type label struct {
		name string
		lng  float64
		lat  float64
	}
	labels := make([]label, 0, 64)
	points := make([]*SourcePoint, 0, len(raw.Points))
	for _, node := range raw.Points {
		lng := jsonFloat(node, "longitude", math.NaN())
		lat := jsonFloat(node, "latitude", math.NaN())
		if math.IsNaN(lng) || math.IsNaN(lat) {
			continue
		}
		name := strings.Join(strings.Fields(jsonText(node, "point_name", "")), "")
		point := &SourcePoint{
			SourceID: jsonLong(node, "id"),
			Name:     name,
			Type:     jsonInt(node, "point_type", -1),
			Lng:      lng,
			Lat:      lat,
		}
		points = append(points, point)
		if point.Type == 0 {
			labels = append(labels, label{name: name, lng: lng, lat: lat})
		}
	}

	// ---------------- 取景 ----------------
	framePts := make([][2]float64, 0, 4096)
	for _, parcel := range parcels {
		if strings.HasPrefix(parcel.Name, "区块") {
			continue
		}
		framePts = append(framePts, parcel.Projected...)
	}
	if len(framePts) == 0 {
		for _, parcel := range parcels {
			framePts = append(framePts, parcel.Projected...)
		}
	}
	if len(framePts) == 0 {
		for _, line := range lines {
			framePts = append(framePts, line.Pts...)
		}
	}
	if len(framePts) == 0 {
		return nil, fmt.Errorf("源系统地图没有有效坐标")
	}

	minLng, maxLng := math.MaxFloat64, -math.MaxFloat64
	minLat, maxLat := math.MaxFloat64, -math.MaxFloat64
	for _, pt := range framePts {
		minLng = math.Min(minLng, pt[0])
		maxLng = math.Max(maxLng, pt[0])
		minLat = math.Min(minLat, pt[1])
		maxLat = math.Max(maxLat, pt[1])
	}
	cosLat := math.Cos(toRadians((minLat + maxLat) / 2))
	centerLng := (minLng + maxLng) / 2
	centerLat := (minLat + maxLat) / 2

	cosRot := math.Cos(toRadians(rotateDeg))
	sinRot := math.Sin(toRadians(rotateDeg))
	minU, maxU := math.MaxFloat64, -math.MaxFloat64
	minV, maxV := math.MaxFloat64, -math.MaxFloat64
	for _, pt := range framePts {
		u, v := metersOf(pt[0], pt[1], centerLng, centerLat, cosLat, cosRot, sinRot)
		minU = math.Min(minU, u)
		maxU = math.Max(maxU, u)
		minV = math.Min(minV, v)
		maxV = math.Max(maxV, v)
	}
	widthM := (maxU - minU) * (1 + viewPad*2)
	heightM := (maxV - minV) * (1 + viewPad*2)
	if widthM/heightM < viewAspect {
		widthM = heightM * viewAspect
	} else {
		heightM = widthM / viewAspect
	}
	scale := ViewW / widthM
	viewH := int(math.Floor(ViewW/viewAspect + 0.5))
	centerU := (minU + maxU) / 2
	centerV := (minV + maxV) / 2
	proj := &projector{
		centerLng: centerLng,
		centerLat: centerLat,
		cosLat:    cosLat,
		cosRot:    cosRot,
		sinRot:    sinRot,
		scale:     scale,
		minU:      centerU - widthM/2,
		minV:      centerV - heightM/2,
	}

	for _, parcel := range parcels {
		parcel.Projected = projectPoints(parcel.Projected, proj)
	}
	for _, point := range points {
		x, y := proj.view(point.Lng, point.Lat)
		point.PX = core.Round1(x)
		point.PY = core.Round1(y)
	}

	// ---------------- 道路要素 ----------------
	result := &Projection{
		ViewW:        int(ViewW),
		ViewH:        viewH,
		PolygonCount: len(parcels),
		LineCount:    len(lines),
		PointCount:   len(points),
		Parcels:      parcels,
		Points:       points,
	}

	sortNo := 1
	lineGeoms := make([][][2]float64, 0, len(lines))
	lineNames := make([]string, 0, len(lines))
	for index, line := range lines {
		length := lineLength(line.Pts)
		if length < minRoadMeters {
			continue
		}
		projected := projectPoints(line.Pts, proj)
		name := fmt.Sprintf("场内道路 %d", line.ID)
		var sumX, sumY float64
		for _, pt := range projected {
			sumX += pt[0]
			sumY += pt[1]
		}
		cx := sumX / float64(len(projected))
		cy := sumY / float64(len(projected))

		widthM := 4.0
		if line.Width >= 9 {
			widthM = 8.0
		}
		road := &core.Road{
			FeatureID:      "L" + strconv.FormatInt(line.ID, 10),
			Name:           name,
			Area:           areaOf(cx, cy, viewH),
			RoadType:       "ROAD",
			PointsJSON:     PointsJSON(projected),
			LengthM:        math.Round(length),
			WidthM:         widthM,
			AllowHalf:      line.Width >= 9,
			SortNo:         sortNo,
			SourceGeometry: lineSources[index],
		}
		sortNo++
		result.Roads = append(result.Roads, road)
		lineGeoms = append(lineGeoms, projected)
		lineNames = append(lineNames, line.Name)
	}

	// 优先使用编辑器「路线」的名称（polylines.line_name，管理台地图编辑器里编辑的“名称”）；
	// 编辑器没填名称的路线再走源系统路名注记点与建筑名兜底命名。
	for i, name := range lineNames {
		if name != "" {
			result.Roads[i].Name = name
		}
	}

	// 用源系统路名注记点给道路命名（多段同名路按从右到左、从上到下编号，详见 road_label_naming.go）。
	labelPoints := make([]sourceLabel, 0, len(labels))
	for _, item := range labels {
		x, y := proj.view(item.lng, item.lat)
		labelPoints = append(labelPoints, sourceLabel{Name: item.name, X: x, Y: y})
	}
	names := AssignRoadNames(result.Roads, lineGeoms, labelPoints, labelMatchDegree*proj.scale*metersPerLat)
	for i, name := range names {
		if name != "" && (i >= len(lineNames) || lineNames[i] == "") {
			result.Roads[i].Name = name
		}
	}

	// 源系统没给路名注记的线段把名字落成「场内道路 N」，这里按空间关系绑到最近建筑上，
	// 命名沿用「建筑名 + 方位 + 路」，绑不上就保留兜底名（详见 road_naming.go）。
	BindFallbackRoadNames(result.Roads, parcels, int(ViewW))

	result.Labels = BuildingLabels(parcels, int(ViewW), viewH)
	result.SVG = buildSVG(parcels, lines, proj, int(ViewW), viewH, result.Labels)
	return result, nil
}

/* ------------------------------- 几何计算 ------------------------------- */

// ParsePoints 解析 "lng,lat;lng,lat" 串，脏点跳过。
func ParsePoints(raw string) [][2]float64 {
	out := make([][2]float64, 0, 64)
	if strings.TrimSpace(raw) == "" {
		return out
	}
	normalized := strings.ReplaceAll(raw, "\n", ";")
	for _, pair := range strings.Split(normalized, ";") {
		fields := strings.FieldsFunc(pair, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\r' })
		if len(fields) < 2 {
			continue
		}
		lng, err1 := strconv.ParseFloat(strings.TrimSpace(fields[0]), 64)
		lat, err2 := strconv.ParseFloat(strings.TrimSpace(fields[1]), 64)
		if err1 != nil || err2 != nil {
			continue
		}
		out = append(out, [2]float64{lng, lat})
	}
	return out
}

func projectPoints(pts [][2]float64, proj *projector) [][2]float64 {
	out := make([][2]float64, len(pts))
	for i, pt := range pts {
		x, y := proj.view(pt[0], pt[1])
		out[i] = [2]float64{core.Round1(x), core.Round1(y)}
	}
	return out
}

func lineLength(pts [][2]float64) float64 {
	sum := 0.0
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		dx := (b[0] - a[0]) * metersPerLng * math.Cos(toRadians((a[1]+b[1])/2))
		dy := (b[1] - a[1]) * metersPerLat
		sum += math.Hypot(dx, dy)
	}
	return sum
}

func distanceToLine(lng, lat float64, pts [][2]float64, cosLat float64) float64 {
	best := math.MaxFloat64
	for i := 1; i < len(pts); i++ {
		x1, y1 := pts[i-1][0], pts[i-1][1]
		x2, y2 := pts[i][0], pts[i][1]
		dx := (x2 - x1) * cosLat
		dy := y2 - y1
		len2 := dx*dx + dy*dy
		if len2 == 0 {
			continue
		}
		ax := (lng - x1) * cosLat
		ay := lat - y1
		t := math.Max(0, math.Min(1, (ax*dx+ay*dy)/len2))
		best = math.Min(best, math.Hypot(ax-t*dx, ay-t*dy))
	}
	return best
}

func areaOf(cx, cy float64, viewH int) string {
	if cy < float64(viewH)*0.34 {
		return "北侧"
	}
	if cy > float64(viewH)*0.7 {
		return "南侧"
	}
	if cx < ViewW*0.34 {
		return "西侧"
	}
	if cx > ViewW*0.7 {
		return "东侧"
	}
	return "中部"
}

/* ------------------------------ 建筑名标签 ------------------------------ */

// BuildingLabels 按面积从大到小依次放，和已放好的标签撞得太狠就跳过。
func BuildingLabels(parcels []*Parcel, viewW, viewH int) []MapLabel {
	named := make([]*Parcel, 0, len(parcels))
	for _, parcel := range parcels {
		if strings.TrimSpace(parcel.Name) != "" && !strings.HasPrefix(parcel.Name, "区块") {
			named = append(named, parcel)
		}
	}
	sort.SliceStable(named, func(i, j int) bool {
		return boxArea(named[i].Projected) > boxArea(named[j].Projected)
	})

	labels := make([]MapLabel, 0, len(named))
	placed := make([][4]float64, 0, len(named))
	for _, parcel := range named {
		if len(parcel.Projected) < 3 {
			continue
		}
		b := boxOf(parcel.Projected)
		if b[2] < 10 || b[3] < 7 {
			continue
		}
		anchor := interiorPoint(parcel.Projected, b)
		if anchor[0] < 0 || anchor[0] > float64(viewW) || anchor[1] < 0 || anchor[1] > float64(viewH) {
			continue
		}
		textW := labelWidth(parcel.Name, LabelSize)
		textH := LabelSize * 1.15
		crowded := false
		for _, other := range placed {
			dx := math.Abs(other[0]-anchor[0]) * 2 / (other[2] + textW)
			dy := math.Abs(other[1]-anchor[1]) * 2 / (other[3] + textH)
			if dx < 0.5 && dy < 0.5 {
				crowded = true
				break
			}
		}
		if crowded {
			continue
		}
		placed = append(placed, [4]float64{anchor[0], anchor[1], textW, textH})
		labels = append(labels, MapLabel{
			Name: parcel.Name,
			X:    core.Round1(anchor[0]),
			Y:    core.Round1(anchor[1]),
			W:    core.Round1(b[2]),
			H:    core.Round1(b[3]),
		})
	}
	return labels
}

// interiorPoint 优先取面积重心，重心在楼外时在框内网格搜「离墙最远」的点。
func interiorPoint(pts [][2]float64, box [6]float64) [2]float64 {
	centroid := centroidOf(pts)
	if contains(pts, centroid[0], centroid[1]) {
		return centroid
	}
	cx, cy := box[4], box[5]
	if contains(pts, cx, cy) {
		return [2]float64{cx, cy}
	}
	const steps = 12
	bestScore := -1.0
	bx, by := cx, cy
	for i := 0; i < steps; i++ {
		for j := 0; j < steps; j++ {
			x := box[0] + (float64(i)+0.5)*box[2]/steps
			y := box[1] + (float64(j)+0.5)*box[3]/steps
			if !contains(pts, x, y) {
				continue
			}
			score := edgeDistance(pts, x, y)
			if score > bestScore {
				bestScore = score
				bx, by = x, y
			}
		}
	}
	return [2]float64{bx, by}
}

func centroidOf(pts [][2]float64) [2]float64 {
	area := 0.0
	sx := 0.0
	sy := 0.0
	for i := 0; i < len(pts); i++ {
		a := pts[i]
		b := pts[(i+1)%len(pts)]
		cross := a[0]*b[1] - b[0]*a[1]
		area += cross
		sx += (a[0] + b[0]) * cross
		sy += (a[1] + b[1]) * cross
	}
	if math.Abs(area) < 1e-9 {
		box := boxOf(pts)
		return [2]float64{box[4], box[5]}
	}
	return [2]float64{sx / (3 * area), sy / (3 * area)}
}

func contains(pts [][2]float64, x, y float64) bool {
	inside := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		xi, yi := pts[i][0], pts[i][1]
		xj, yj := pts[j][0], pts[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
	}
	return inside
}

func edgeDistance(pts [][2]float64, x, y float64) float64 {
	best := math.MaxFloat64
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		x1, y1 := pts[j][0], pts[j][1]
		x2, y2 := pts[i][0], pts[i][1]
		dx := x2 - x1
		dy := y2 - y1
		len2 := dx*dx + dy*dy
		t := 0.0
		if len2 != 0 {
			t = math.Max(0, math.Min(1, ((x-x1)*dx+(y-y1)*dy)/len2))
		}
		best = math.Min(best, math.Hypot(x-(x1+t*dx), y-(y1+t*dy)))
	}
	return best
}

// labelWidth 中文按 1 个字宽、ASCII 按 0.56 个字宽估标签宽度。
func labelWidth(text string, size float64) float64 {
	units := 0.0
	for _, r := range text {
		if r < 128 {
			units += 0.56
		} else {
			units += 1
		}
	}
	return units * size
}

func boxArea(pts [][2]float64) float64 {
	box := boxOf(pts)
	return box[2] * box[3]
}

// boxOf 返回 [minX,minY,width,height,centerX,centerY]。
func boxOf(pts [][2]float64) [6]float64 {
	minX, minY := math.MaxFloat64, math.MaxFloat64
	maxX, maxY := -math.MaxFloat64, -math.MaxFloat64
	for _, pt := range pts {
		minX = math.Min(minX, pt[0])
		minY = math.Min(minY, pt[1])
		maxX = math.Max(maxX, pt[0])
		maxY = math.Max(maxY, pt[1])
	}
	return [6]float64{minX, minY, maxX - minX, maxY - minY, minX + (maxX-minX)/2, minY + (maxY-minY)/2}
}

/* ------------------------------- 要素装配 ------------------------------- */

// Features 对应 MapProjector.features：只有道路会进前端地图接口。
func Features(roads []*core.Road) []core.MapFeatureVO {
	features := make([]core.MapFeatureVO, 0, len(roads))
	for _, road := range roads {
		features = append(features, core.MapFeatureVO{
			ID:   road.FeatureID,
			Type: road.RoadType,
			Name: road.Name,
			Area: road.Area,
			Geometry: &core.MapGeometryVO{
				Kind:    "polyline",
				Points:  rawPoints(road.PointsJSON),
				LengthM: road.LengthM,
			},
			Props: &core.MapPropsVO{
				Width:        road.WidthM,
				AllowHalf:    road.AllowHalf,
				BuildingName: road.BuildingName,
				NameSource:   road.NameSource,
			},
		})
	}
	return features
}

func rawPoints(pointsJSON string) any {
	trimmed := strings.TrimSpace(pointsJSON)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return []any{}
	}
	return json.RawMessage(trimmed)
}

// PointsJSON 输出 [[x,y],[x,y]]，数值按 Java 的 fmt（整数不带小数点）。
func PointsJSON(pts [][2]float64) string {
	var builder strings.Builder
	builder.WriteString("[")
	for i, pt := range pts {
		if i > 0 {
			builder.WriteString(",")
		}
		builder.WriteString("[")
		builder.WriteString(fmtNum(pt[0]))
		builder.WriteString(",")
		builder.WriteString(fmtNum(pt[1]))
		builder.WriteString("]")
	}
	builder.WriteString("]")
	return builder.String()
}

// fmtNum 与 Java 的 String.valueOf(double) 对齐：整数输出整型，其余输出最短往返表示。
func fmtNum(value float64) string {
	if value == math.RoundToEven(value) && !math.IsInf(value, 0) && !math.IsNaN(value) {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}
