package data

import (
	"context"

	"roadoccupy.local/server/internal/project"
)

// projectCode 当前请求上下文对应的项目标识；未经过中间件（如单元测试）时回退默认项目。
func projectCode(ctx context.Context) string {
	return project.Code(ctx)
}

// EnsureProjectBaseline 为新接入项目补齐最小可用基线数据：
//   - 三个系统内置流程节点（提交 / 片区经理审批 / 场保部审批）；
//   - 默认车辆与道路图例。
//
// 已存在的数据不覆盖，保证管理台里改过的配置升级 / 重启后保持不变。
// 新增项目只需在 config/projects.json 补充配置，启动后即可拥有完整管理功能。
func EnsureProjectBaseline(ctx context.Context, ex Ex, code string) error {
	if code == "" {
		return nil
	}
	if err := ensureProjectProcessNodes(ctx, ex, code); err != nil {
		return err
	}
	return ensureProjectLegends(ctx, ex, code)
}

func ensureProjectProcessNodes(ctx context.Context, ex Ex, code string) error {
	_, err := ex.ExecContext(ctx,
		`insert ignore into process_node
		 (project_code, node_key, name, node_type, before_status, approve_status, reject_status,
		  role_code, description, enabled, builtin, sort_no)
		 values
		 (?, 'SUBMIT', '提交申请', 'SUBMIT', 'DRAFT', 'PENDING', 'REJECTED',
		  'LABOR', '劳务分包填写占道信息并提交，单据由草稿转为待审批。', true, true, 1),
		 (?, 'AREA_APPROVAL', '片区经理审批', 'APPROVAL', 'PENDING', 'SITE_PENDING', 'REJECTED',
		  'AREA_MANAGER', '片区经理对管辖范围内的占道申请进行第一级审批，通过后转场保部终审。', true, true, 2),
		 (?, 'SITE_APPROVAL', '场保部审批', 'APPROVAL', 'SITE_PENDING', 'APPROVED', 'REJECTED',
		  'MANAGER', '场保部进行第二级终审，通过后占道申请正式生效。', true, true, 3)`,
		code, code, code)
	return err
}

func ensureProjectLegends(ctx context.Context, ex Ex, code string) error {
	_, err := ex.ExecContext(ctx,
		`insert ignore into map_legend
		 (project_code, legend_type, name, color, shape, vehicle_type, road_tone, description, sort_no, enabled)
		 values
		 (?, 'VEHICLE', '汽车吊', '#1d4ed8', 'square', '汽车吊', NULL, '汽车吊车型图例与地图点位样式', 10, 1),
		 (?, 'VEHICLE', '天泵', '#0284c7', 'circle', '天泵', NULL, '天泵车型图例与地图点位样式', 20, 1),
		 (?, 'VEHICLE', '随车吊', '#059669', 'diamond', '随车吊', NULL, '随车吊车型图例与地图点位样式', 30, 1),
		 (?, 'VEHICLE', '地泵', '#7c3aed', 'triangle', '地泵', NULL, '地泵车型图例与地图点位样式', 40, 1),
		 (?, 'VEHICLE', '登高车', '#c026d3', 'star', '登高车', NULL, '登高车车型图例与地图点位样式', 50, 1),
		 (?, 'VEHICLE', '其他', '#6b7785', 'target', '其他', NULL, '未登记或历史车型的兜底图例', 60, 1),
		 (?, 'ROAD', '全幅', '#e23b3b', 'circle', NULL, 'FULL', '全幅占道路段高亮色', 10, 1),
		 (?, 'ROAD', '半幅', '#f0b429', 'circle', NULL, 'HALF', '半幅占道路段高亮色', 20, 1),
		 (?, 'ROAD', '不占道', '#2fa36b', 'circle', NULL, 'FREE', '未占道路段底色', 30, 1),
		 (?, 'ROAD', '占道冲突', '#7a45d6', 'circle', NULL, 'CONFLICT', '冲突占道路段高亮色', 40, 1)`,
		code, code, code, code, code, code, code, code, code, code)
	return err
}
