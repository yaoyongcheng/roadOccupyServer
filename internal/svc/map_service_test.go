package svc

import (
	"testing"

	"roadoccupy.local/server/internal/core"
)

// 1019 这类多路段单据：车辆绑定到某段后，只有那一段出车辆行；
// 没绑定路段的「整单车辆」则在每条路段上都成立（点位取该段中点、幅别取该段幅别）。
func TestRoadSliceOfVehicleBinding(t *testing.T) {
	segID20, segID21 := int64(20), int64(21)
	at89 := 89
	start, end := "08:00", "18:00"

	app := &core.Application{
		StartTime: "08:00",
		EndTime:   "18:00",
		Segments: []core.ApplicationSegment{
			{ID: segID20, FeatureID: "L4526", StartM: 0, EndM: 178, OccupyType: core.OccupyFull, SortNo: 0},
			{ID: segID21, FeatureID: "L4509", StartM: 0, EndM: 364, OccupyType: core.OccupyHalf, SortNo: 1},
		},
	}

	bound := core.ApplicationVehicle{
		SegmentID: &segID20, VehicleType: "汽车吊", Quantity: 1,
		StartTime: &start, EndTime: &end, AtM: &at89,
	}
	app.Vehicles = []core.ApplicationVehicle{bound}

	_, first := roadSliceOf(app, "L4526")
	if len(first) != 1 || first[0].Type != "汽车吊" || first[0].Count != 1 || first[0].OccupyType != "FULL" {
		t.Fatalf("L4526 应有一行汽车吊全幅，实得 %+v", first)
	}
	if first[0].AtM == nil || *first[0].AtM != 89 {
		t.Fatalf("L4526 点位应沿用车辆自身 atM=89，实得 %v", first[0].AtM)
	}

	_, second := roadSliceOf(app, "L4509")
	if len(second) != 0 {
		t.Fatalf("车辆已绑定 L4526，L4509 不应出现车辆行，实得 %+v", second)
	}

	// 把车辆改成「整单车辆」（segment_id 为空）后，两条路段都应补出车辆行
	unbound := core.ApplicationVehicle{VehicleType: "汽车吊", Quantity: 2}
	app.Vehicles = []core.ApplicationVehicle{unbound}

	_, first = roadSliceOf(app, "L4526")
	if len(first) != 1 || first[0].Count != 2 || first[0].OccupyType != "FULL" {
		t.Fatalf("整单车辆应补到 L4526（全幅、2 辆），实得 %+v", first)
	}
	if first[0].AtM == nil || *first[0].AtM != 89 {
		t.Fatalf("L4526 整单车辆点位应取该段中点 89，实得 %v", first[0].AtM)
	}

	_, second = roadSliceOf(app, "L4509")
	if len(second) != 1 || second[0].Count != 2 || second[0].OccupyType != "HALF" {
		t.Fatalf("整单车辆应补到 L4509（半幅、2 辆），实得 %+v", second)
	}
	if second[0].AtM == nil || *second[0].AtM != 182 {
		t.Fatalf("L4509 整单车辆点位应取该段中点 182，实得 %v", second[0].AtM)
	}
	if second[0].StartTime != "08:00" || second[0].EndTime != "18:00" {
		t.Fatalf("时段应沿用单据时段，实得 %s-%s", second[0].StartTime, second[0].EndTime)
	}
}

// 没有车辆的纯占道单：stops 为空，前端按「路段占道」渲染。
func TestRoadSliceOfNoVehicles(t *testing.T) {
	app := &core.Application{
		StartTime: "08:00",
		EndTime:   "18:00",
		Segments: []core.ApplicationSegment{
			{ID: 1, FeatureID: "L4526", StartM: 0, EndM: 178, OccupyType: core.OccupyFull},
		},
	}
	segment, stops := roadSliceOf(app, "L4526")
	if segment.FeatureID != "L4526" {
		t.Fatalf("应取到 L4526 路段，实得 %+v", segment)
	}
	if len(stops) != 0 {
		t.Fatalf("没有车辆时 stops 应为空，实得 %+v", stops)
	}
}
