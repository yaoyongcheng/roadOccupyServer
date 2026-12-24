package svc

import (
	"strings"
	"testing"

	"roadoccupy.local/server/internal/core"
)

func TestValidateMapLegendSave(t *testing.T) {
	validVehicle := &MapLegendSaveRequest{
		LegendType:  "VEHICLE",
		Name:        "汽车吊",
		Color:       "#1D4ED8",
		Shape:       "square",
		VehicleType: "汽车吊",
	}
	if errs := ValidateMapLegendSave(validVehicle); len(errs) != 0 {
		t.Fatalf("合法车辆图例不应报错：%+v", errs)
	}
	validRoad := &MapLegendSaveRequest{
		LegendType: "ROAD",
		Name:       "全幅",
		Color:      "#E23B3B",
		Shape:      "square",
		RoadTone:   "FULL",
	}
	if errs := ValidateMapLegendSave(validRoad); len(errs) != 0 {
		t.Fatalf("合法道路图例不应报错：%+v", errs)
	}
	customVehicle := &MapLegendSaveRequest{
		LegendType:  "VEHICLE",
		Name:        "曲臂车",
		Color:       "#E23B3B",
		Shape:       "poly:6",
		VehicleType: "曲臂车",
	}
	if errs := ValidateMapLegendSave(customVehicle); len(errs) != 0 {
		t.Fatalf("自定义车辆类型与自定义形状不应报错：%+v", errs)
	}
	customStar := &MapLegendSaveRequest{
		LegendType:  "VEHICLE",
		Name:        "八角吊",
		Color:       "#E23B3B",
		Shape:       "star:8",
		VehicleType: "八角吊",
	}
	if errs := ValidateMapLegendSave(customStar); len(errs) != 0 {
		t.Fatalf("自定义星形形状不应报错：%+v", errs)
	}

	cases := []struct {
		name  string
		req   MapLegendSaveRequest
		field string
	}{
		{"缺少类型", MapLegendSaveRequest{Name: "X", Color: "#112233", Shape: "square"}, "legendType"},
		{"非法类型", MapLegendSaveRequest{LegendType: "OTHER", Name: "X", Color: "#112233", Shape: "square"}, "legendType"},
		{"缺少名称", MapLegendSaveRequest{LegendType: "VEHICLE", Color: "#112233", Shape: "square", VehicleType: "汽车吊"}, "name"},
		{"名称过长", MapLegendSaveRequest{LegendType: "VEHICLE", Name: strings.Repeat("吊", 21), Color: "#112233", Shape: "square", VehicleType: "汽车吊"}, "name"},
		{"缺少颜色", MapLegendSaveRequest{LegendType: "VEHICLE", Name: "X", Shape: "square", VehicleType: "汽车吊"}, "color"},
		{"颜色格式错误", MapLegendSaveRequest{LegendType: "VEHICLE", Name: "X", Color: "red", Shape: "square", VehicleType: "汽车吊"}, "color"},
		{"缺少形状", MapLegendSaveRequest{LegendType: "VEHICLE", Name: "X", Color: "#112233", VehicleType: "汽车吊"}, "shape"},
		{"非法形状", MapLegendSaveRequest{LegendType: "VEHICLE", Name: "X", Color: "#112233", Shape: "hexagon", VehicleType: "汽车吊"}, "shape"},
		{"自定义形状边数过多", MapLegendSaveRequest{LegendType: "VEHICLE", Name: "X", Color: "#112233", Shape: "poly:13", VehicleType: "汽车吊"}, "shape"},
		{"自定义形状边数过少", MapLegendSaveRequest{LegendType: "VEHICLE", Name: "X", Color: "#112233", Shape: "star:2", VehicleType: "汽车吊"}, "shape"},
		{"车辆图例缺少车辆类型", MapLegendSaveRequest{LegendType: "VEHICLE", Name: "X", Color: "#112233", Shape: "square"}, "vehicleType"},
		{"车辆图例车辆类型过长", MapLegendSaveRequest{LegendType: "VEHICLE", Name: "X", Color: "#112233", Shape: "poly:6", VehicleType: strings.Repeat("车", 21)}, "vehicleType"},
		{"道路图例缺少道路状态", MapLegendSaveRequest{LegendType: "ROAD", Name: "全幅", Color: "#112233", Shape: "square"}, "roadTone"},
		{"道路图例非法道路状态", MapLegendSaveRequest{LegendType: "ROAD", Name: "全幅", Color: "#112233", Shape: "square", RoadTone: "FULL_WIDTH"}, "roadTone"},
		{"说明过长", MapLegendSaveRequest{LegendType: "VEHICLE", Name: "X", Color: "#112233", Shape: "square", VehicleType: "汽车吊", Description: strings.Repeat("说", 121)}, "description"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := ValidateMapLegendSave(&tc.req)
			if len(errs) == 0 {
				t.Fatalf("应校验失败")
			}
			found := false
			for _, item := range errs {
				if item.Field == tc.field && strings.TrimSpace(item.Message) != "" {
					found = true
				}
			}
			if !found {
				t.Fatalf("期望字段 %s 报错，实得 %+v", tc.field, errs)
			}
		})
	}
}

func TestValidateMapLegendStatus(t *testing.T) {
	if errs := ValidateMapLegendStatus(&MapLegendStatusRequest{}); len(errs) != 1 || errs[0].Field != "enabled" {
		t.Fatalf("未传 enabled 应报错，实得 %+v", errs)
	}
	on := true
	if errs := ValidateMapLegendStatus(&MapLegendStatusRequest{Enabled: &on}); len(errs) != 0 {
		t.Fatalf("已传 enabled 不应报错：%+v", errs)
	}
}

func TestCoreLegendLabels(t *testing.T) {
	if core.LegendTypeLabel("VEHICLE") != "车辆图例" || core.LegendTypeLabel("ROAD") != "道路图例" {
		t.Fatalf("图例类型标签不正确")
	}
	if core.LegendShapeLabel("square") != "方形" || core.RoadToneLabel("CONFLICT") != "占道冲突" {
		t.Fatalf("图例形状 / 道路状态标签不正确")
	}
	if !core.IsLegendVehicleType("登高车") || core.IsLegendVehicleType("挖掘机") {
		t.Fatalf("内置车辆类型合法性判断不正确")
	}
	if !core.IsValidLegendVehicleType("挖掘机") || core.IsValidLegendVehicleType(strings.Repeat("车", 21)) {
		t.Fatalf("自定义车辆类型名称校验不正确")
	}
	if core.LegendShapeLabel("poly:6") != "六边形" || core.LegendShapeLabel("star:8") != "八角星" {
		t.Fatalf("自定义形状标签不正确：%s / %s", core.LegendShapeLabel("poly:6"), core.LegendShapeLabel("star:8"))
	}
	if !core.IsValidLegendShape("poly:5") || core.IsValidLegendShape("poly:13") || core.IsValidLegendShape("hexagon") {
		t.Fatalf("自定义形状合法性判断不正确")
	}
}
