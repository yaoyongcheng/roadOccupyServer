package svc

import (
	"context"
	"strings"

	"roadoccupy.local/server/internal/project"
)

// projectSiteName 当前项目的展示名（地图 site 接口返回的 projectName）。
func projectSiteName(ctx context.Context) string {
	item := project.Effective(ctx)
	if item == nil {
		return ""
	}
	if name := strings.TrimSpace(item.AdminName()); name != "" {
		return name
	}
	return item.EffectiveMobileName()
}
