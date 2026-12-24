package svc

import (
	"context"
	"strings"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// vehicleTypeCatalog 返回最新可选车辆类型：内置类型在前，其后是图例管理中配置过的
// 自定义车辆类型（含停用，保持图例顺序并去重）。
// /api/meta 下发给移动端车辆下拉、申请保存校验共用这一口径，避免两处漂移。
func vehicleTypeCatalog(ctx context.Context, store *data.Store) ([]string, error) {
	out := make([]string, 0, len(core.VehicleTypes)+8)
	seen := make(map[string]bool, len(core.VehicleTypes)+8)
	for _, name := range core.VehicleTypes {
		out = append(out, name)
		seen[name] = true
	}
	var values *data.MapLegendDistinctValues
	err := store.Read(ctx, func(ex data.Ex) error {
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
	if values != nil {
		for _, name := range values.VehicleTypes {
			name = strings.TrimSpace(name)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	return out, nil
}
