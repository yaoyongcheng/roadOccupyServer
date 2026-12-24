package svc

import (
	"context"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

/* ------------------------------- 图例管理 ------------------------------- */

// ListMapLegends 图例列表：关键字（名称 / 说明 / 车辆类型）、车辆类型、图例类型、启用状态筛选 + 分页。
func (s *AdminService) ListMapLegends(ctx context.Context, keyword, vehicleType, legendType string,
	enabled *bool, page, size int) (*core.PageResult[core.MapLegendVO], error) {
	legendType = normalizeLegendType(legendType)
	if legendType != "" && !core.IsValidLegendType(legendType) {
		return nil, core.Invalid("图例类型筛选值不正确")
	}
	vehicleType = strings.TrimSpace(vehicleType)
	if vehicleType != "" && !core.IsValidLegendVehicleType(vehicleType) {
		return nil, core.Invalid("车辆类型筛选值不正确")
	}
	var (
		list  []*core.MapLegendVO
		total int64
	)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, count, err := data.ListMapLegends(ctx, ex, data.MapLegendFilter{
			Keyword:     strings.TrimSpace(keyword),
			VehicleType: vehicleType,
			LegendType:  legendType,
			Enabled:     enabled,
			Page:        page,
			Size:        size,
		})
		list, total = loaded, count
		return err
	})
	if err != nil {
		return nil, err
	}
	items := make([]core.MapLegendVO, 0, len(list))
	for _, legend := range list {
		items = append(items, *legend)
	}
	result := core.NewPage(items, page, size, total)
	return &result, nil
}

// MapLegendOptions 图例表单可选项目录：内置车辆类型 / 形状 + 现有图例中使用过的自定义项，
// 供管理台「选择已有」使用；自定义项保存后即进入该目录，后续可直接选择。
func (s *AdminService) MapLegendOptions(ctx context.Context) (*core.MapLegendOptionsVO, error) {
	var values *data.MapLegendDistinctValues
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.ListMapLegendDistinctValues(ctx, ex)
		if err != nil {
			return err
		}
		values = loaded
		return nil
	})
	if err != nil {
		return nil, err
	}
	if values == nil {
		values = &data.MapLegendDistinctValues{}
	}
	out := &core.MapLegendOptionsVO{
		VehicleTypes: make([]string, 0, len(core.VehicleTypes)+len(values.VehicleTypes)),
		Shapes:       make([]core.LegendShapeOption, 0, len(values.Shapes)+6),
		Colors:       make([]string, 0, len(values.Colors)),
	}
	seenVehicleTypes := make(map[string]bool, len(core.VehicleTypes))
	for _, name := range core.VehicleTypes {
		out.VehicleTypes = append(out.VehicleTypes, name)
		seenVehicleTypes[name] = true
	}
	for _, name := range values.VehicleTypes {
		if name == "" || seenVehicleTypes[name] {
			continue
		}
		seenVehicleTypes[name] = true
		out.VehicleTypes = append(out.VehicleTypes, name)
	}
	seenShapes := make(map[string]bool, 6)
	for _, shape := range core.LegendShapes() {
		out.Shapes = append(out.Shapes, shape)
		seenShapes[shape.Value] = true
	}
	for _, shape := range values.Shapes {
		if shape == "" || seenShapes[shape] || !core.IsValidLegendShape(shape) {
			continue
		}
		seenShapes[shape] = true
		out.Shapes = append(out.Shapes, core.LegendShapeOption{
			Value:  shape,
			Label:  core.LegendShapeLabel(shape),
			Custom: true,
		})
	}
	seenColors := make(map[string]bool, len(values.Colors))
	for _, color := range values.Colors {
		if color == "" || seenColors[color] {
			continue
		}
		seenColors[color] = true
		out.Colors = append(out.Colors, color)
	}
	return out, nil
}

// VehicleTypes 移动端车辆类型下拉与申请保存校验共用的最新车辆类型列表：
// 内置类型 + 图例管理中配置过的自定义车辆类型。
func (s *AdminService) VehicleTypes(ctx context.Context) ([]string, error) {
	return vehicleTypeCatalog(ctx, s.store)
}

// EnabledMapLegends 全部启用中的图例（/api/meta 与总图批量接口下发给移动端）。
func (s *AdminService) EnabledMapLegends(ctx context.Context) ([]core.MapLegendVO, error) {
	list := make([]core.MapLegendVO, 0, 10)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.ListEnabledMapLegends(ctx, ex)
		if err != nil {
			return err
		}
		list = loaded
		return nil
	})
	return list, err
}

func normalizedLegend(req *MapLegendSaveRequest) *core.MapLegendVO {
	legendType := normalizeLegendType(req.LegendType)
	legend := &core.MapLegendVO{
		LegendType:  legendType,
		Name:        strings.TrimSpace(req.Name),
		Color:       normalizeLegendColor(req.Color),
		Shape:       normalizeLegendShape(req.Shape),
		Description: strings.TrimSpace(req.Description),
	}
	if legendType == core.LegendTypeVehicle {
		legend.VehicleType = strings.TrimSpace(req.VehicleType)
	} else {
		legend.RoadTone = normalizeLegendRoadTone(req.RoadTone)
	}
	return legend
}

func legendBindingConflictError(conflict *core.MapLegendVO) error {
	if conflict == nil {
		return nil
	}
	if conflict.LegendType == core.LegendTypeVehicle {
		return core.State("车辆类型「" + conflict.VehicleType + "」已启用图例「" + conflict.Name +
			"」，请先停用或编辑原图例后再保存")
	}
	return core.State("道路状态「" + core.RoadToneLabel(conflict.RoadTone) + "」已启用图例「" + conflict.Name +
		"」，请先停用或编辑原图例后再保存")
}

// CreateMapLegend 新增图例：同类型名称唯一；启用时同一绑定对象只能有一条启用图例。
func (s *AdminService) CreateMapLegend(ctx context.Context,
	req *MapLegendSaveRequest) (*core.MapLegendVO, error) {
	legend := normalizedLegend(req)
	if req.Enabled != nil {
		legend.Enabled = *req.Enabled
	} else {
		legend.Enabled = true
	}
	var created *core.MapLegendVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		duplicate, err := data.MapLegendNameExists(ctx, ex, legend.LegendType, legend.Name, 0)
		if err != nil {
			return err
		}
		if duplicate {
			return core.State("已存在同名图例，请更换名称")
		}
		if legend.Enabled {
			conflict, err := data.MapLegendBindingConflict(ctx, ex, legend.LegendType, legend.VehicleType, legend.RoadTone, 0)
			if err != nil {
				return err
			}
			if conflict != nil {
				return legendBindingConflictError(conflict)
			}
		}
		sortNo, err := data.NextMapLegendSortNo(ctx, ex, legend.LegendType)
		if err != nil {
			return err
		}
		legend.SortNo = sortNo
		now := time.Now()
		id, err := data.InsertMapLegend(ctx, ex, legend, now)
		if err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("已存在同名图例，请更换名称")
			}
			return err
		}
		saved, err := data.FindMapLegendByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("图例创建失败")
		}
		created = saved
		return nil
	})
	return created, err
}

// UpdateMapLegend 编辑图例名称、颜色、形状、绑定对象与说明（启停由单独接口维护）。
func (s *AdminService) UpdateMapLegend(ctx context.Context, id int64,
	req *MapLegendSaveRequest) (*core.MapLegendVO, error) {
	next := normalizedLegend(req)
	var updated *core.MapLegendVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		current, err := data.FindMapLegendByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if current == nil {
			return core.NotFound("图例不存在")
		}
		duplicate, err := data.MapLegendNameExists(ctx, ex, next.LegendType, next.Name, id)
		if err != nil {
			return err
		}
		if duplicate {
			return core.State("已存在同名图例，请更换名称")
		}
		if current.Enabled {
			conflict, err := data.MapLegendBindingConflict(ctx, ex, next.LegendType, next.VehicleType, next.RoadTone, id)
			if err != nil {
				return err
			}
			if conflict != nil {
				return legendBindingConflictError(conflict)
			}
		}
		next.ID = current.ID
		next.SortNo = current.SortNo
		next.Enabled = current.Enabled
		if err := data.UpdateMapLegend(ctx, ex, next, time.Now()); err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("已存在同名图例，请更换名称")
			}
			return err
		}
		saved, err := data.FindMapLegendByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("图例不存在")
		}
		updated = saved
		return nil
	})
	return updated, err
}

// SetMapLegendEnabled 启用 / 停用图例：启用时校验同一绑定对象没有其它启用图例。
func (s *AdminService) SetMapLegendEnabled(ctx context.Context, id int64, enabled bool) (*core.MapLegendVO, error) {
	var updated *core.MapLegendVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		legend, err := data.FindMapLegendByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if legend == nil {
			return core.NotFound("图例不存在")
		}
		if legend.Enabled != enabled {
			if enabled {
				conflict, err := data.MapLegendBindingConflict(ctx, ex, legend.LegendType, legend.VehicleType, legend.RoadTone, id)
				if err != nil {
					return err
				}
				if conflict != nil {
					return legendBindingConflictError(conflict)
				}
			}
			if err := data.UpdateMapLegendEnabled(ctx, ex, id, enabled, time.Now()); err != nil {
				return err
			}
		}
		saved, err := data.FindMapLegendByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("图例不存在")
		}
		updated = saved
		return nil
	})
	return updated, err
}

// DeleteMapLegend 删除图例；删除后移动端不再下发该图例，缺失绑定时使用默认样式兜底。
func (s *AdminService) DeleteMapLegend(ctx context.Context, id int64) error {
	return s.store.Write(ctx, func(ex data.Ex) error {
		legend, err := data.FindMapLegendByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if legend == nil {
			return core.NotFound("图例不存在")
		}
		return data.DeleteMapLegend(ctx, ex, id)
	})
}
