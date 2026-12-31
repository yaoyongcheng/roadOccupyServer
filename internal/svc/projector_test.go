package svc

import "testing"

// 编辑器「路线」的 line_name 应优先作为道路名称同步，即使源系统还有路名注记点；
// 没有 line_name 的路线继续沿用注记点 / 建筑名兜底命名。
func TestProjectPrefersSourceLineName(t *testing.T) {
	raw := &RawMap{
		Polylines: []map[string]any{
			{
				"id":            float64(4690),
				"line_name":     " 5#储能电芯车间北路 ",
				"line_position": "114.250000,30.392000;114.251000,30.393000",
				"line_color":    "#9AE59D",
				"line_width":    float64(9),
			},
			{
				"id":            float64(4600),
				"line_name":     "",
				"line_position": "114.252000,30.392000;114.253000,30.393000",
				"line_color":    "#9AE59D",
				"line_width":    float64(9),
			},
		},
	}
	projection, err := Project(raw)
	if err != nil {
		t.Fatalf("投影失败：%v", err)
	}
	if len(projection.Roads) != 2 {
		t.Fatalf("应投影出 2 条道路，实得 %d", len(projection.Roads))
	}
	if got := projection.Roads[0].Name; got != "5#储能电芯车间北路" {
		t.Fatalf("道路名称应取自 line_name 并去除首尾空白，实得 %q", got)
	}
	if got := projection.Roads[1].Name; got != "场内道路 4600" {
		t.Fatalf("没有 line_name 的道路应保留兜底名，实得 %q", got)
	}
}

// 有编辑器 line_name 时，不应被路名注记点覆盖。
func TestProjectLineNameBeatsLabelPoint(t *testing.T) {
	raw := &RawMap{
		Polylines: []map[string]any{
			{
				"id":            float64(4690),
				"line_name":     "5#储能电芯车间北路",
				"line_position": "114.250000,30.392000;114.251000,30.393000",
				"line_color":    "#9AE59D",
				"line_width":    float64(9),
			},
		},
		Points: []map[string]any{
			{
				"id":         9001,
				"point_name": "旧路名注记",
				"point_type": 0,
				"longitude":  114.2505,
				"latitude":   30.3925,
			},
		},
	}
	projection, err := Project(raw)
	if err != nil {
		t.Fatalf("投影失败：%v", err)
	}
	if len(projection.Roads) != 1 {
		t.Fatalf("应投影出 1 条道路，实得 %d", len(projection.Roads))
	}
	if got := projection.Roads[0].Name; got != "5#储能电芯车间北路" {
		t.Fatalf("编辑器 line_name 优先级应高于路名注记点，实得 %q", got)
	}
}
