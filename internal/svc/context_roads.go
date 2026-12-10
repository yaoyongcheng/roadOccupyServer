package svc

import "math"

// 厂区外围道路：源系统地图上画着、但不在 polygons/polylines 接口里的那几条市政路。
// 坐标是 GCJ-02，与源系统矢量同一基准；这里与 Java 侧 MapContextRoads 完全一致。

type ContextRoad struct {
	Name    string
	Points  [][2]float64
	WidthM  float64
	Fill    string
	Casing  string
	Label   bool
	LabelAt float64
}

const (
	metersPerLat = 110540.0
	metersPerLng = 111320.0
)

var goldenGarden = [][2]float64{
	{114.257641, 30.399346},
	{114.257719, 30.398916},
	{114.257829, 30.398487},
	{114.257886, 30.398057},
	{114.257970, 30.397627},
	{114.258054, 30.397197},
	{114.258137, 30.396768},
	{114.258216, 30.396338},
	{114.258268, 30.395908},
	{114.258320, 30.395479},
	{114.258362, 30.395049},
	{114.258388, 30.394619},
	{114.258441, 30.394028},
	{114.258498, 30.393599},
	{114.258566, 30.393169},
	{114.258639, 30.392739},
	{114.258723, 30.392309},
	{114.258843, 30.391665},
	{114.258995, 30.391128},
	{114.258968, 30.390537},
	{114.258968, 30.390107},
	{114.258953, 30.389678},
	{114.258932, 30.389248},
}

var longjiahuBridge = [][2]float64{
	{114.246187, 30.393599},
	{114.245999, 30.393169},
	{114.245738, 30.392739},
	{114.245456, 30.392309},
	{114.245210, 30.391880},
	{114.244964, 30.391450},
	{114.244718, 30.391020},
	{114.244488, 30.390591},
	{114.244258, 30.390161},
	{114.244039, 30.389731},
	{114.243830, 30.389302},
	{114.243804, 30.389248},
}

const (
	wuxianSplitLat  = 30.397627
	serviceOffsetM  = 26.0
)

var contextRoads = buildContextRoads()

func BuildContextRoads() []ContextRoad { return contextRoads }

func buildContextRoads() []ContextRoad {
	roads := make([]ContextRoad, 0, 5)

	north := make([][2]float64, 0, len(goldenGarden))
	for _, pt := range goldenGarden {
		if pt[1] >= wuxianSplitLat {
			north = append(north, pt)
		}
	}
	if len(north) >= 2 {
		// 现场路牌与业主截图都是「武威路」，旧数据里的「武咸路」是笔误。
		roads = append(roads, ContextRoad{Name: "武威路", Points: north, WidthM: 34, Fill: "#FFF0BB", Casing: "#FFFFFF", Label: true, LabelAt: 0.45})
	}
	roads = append(roads, ContextRoad{Name: "黄金园路", Points: goldenGarden, WidthM: 34, Fill: "#FFF0BB", Casing: "#FFFFFF", Label: true, LabelAt: 0.72})
	roads = append(roads,
		ContextRoad{Name: "黄金园路辅路", Points: offsetLine(goldenGarden, -serviceOffsetM), WidthM: 8, Fill: "#FFFFFF", Casing: "#C9D0D8", Label: true, LabelAt: 0.3},
		ContextRoad{Name: "黄金园路辅路", Points: offsetLine(goldenGarden, serviceOffsetM), WidthM: 8, Fill: "#FFFFFF", Casing: "#C9D0D8", Label: false, LabelAt: 0.5},
	)
	// 桥名不在「路名白名单」里，重新同步快照后也不该重新冒出来。
	roads = append(roads, ContextRoad{Name: "龙家湖大桥", Points: longjiahuBridge, WidthM: 30, Fill: "#FFAC4D", Casing: "#E08A2B", Label: false, LabelAt: 0.5})
	return roads
}

// offsetLine 沿中心线法线平移一段距离（米，正数向东侧）。
func offsetLine(line [][2]float64, meters float64) [][2]float64 {
	cosLat := math.Cos(toRadians(line[len(line)/2][1]))
	out := make([][2]float64, len(line))
	for i := range line {
		prev := line[maxInt(0, i-1)]
		next := line[minInt(len(line)-1, i+1)]
		dx := (next[0] - prev[0]) * metersPerLng * cosLat
		dy := (next[1] - prev[1]) * metersPerLat
		length := math.Hypot(dx, dy)
		if length == 0 {
			out[i] = line[i]
			continue
		}
		nx := dy / length
		ny := -dx / length
		out[i][0] = line[i][0] + meters*nx/(metersPerLng*cosLat)
		out[i][1] = line[i][1] + meters*ny/metersPerLat
	}
	return out
}

func toRadians(deg float64) float64 { return deg * math.Pi / 180 }

func toDegrees(rad float64) float64 { return rad * 180 / math.Pi }

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
