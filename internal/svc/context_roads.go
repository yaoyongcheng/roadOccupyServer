package svc

import "math"

// 厂区外围市政路的叠加层（武威路 / 黄金园路 / 黄金园路辅路 / 龙家湖大桥）。
//
// 2026-12-10 起整层下线：地图只展示厂区地块与场内道路，外围市政路连道路带、
// 路名注记一起不再绘制。保留类型与空集合，底图的 context-roads / context-labels
// 两个分组自然为空；前端 map.ts 读不到 context-roads 折线时也不再外扩视野。
//
// 原几何表（goldenGarden / longjiahuBridge）与 offsetLine 已一并删除，
// 要恢复这层叠加，需要重新按源系统地图抄一遍坐标。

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

var contextRoads []ContextRoad

func BuildContextRoads() []ContextRoad { return contextRoads }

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
