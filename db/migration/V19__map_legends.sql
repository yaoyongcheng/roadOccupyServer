-- =============================================================================
-- V19 图例管理
--
-- 在管理台「地图与片区 / 图例管理」中配置移动端占道总图、实时地图、审批详情
-- 与导出文件展示的图例：
--   - legend_type=VEHICLE：绑定车辆类型（汽车吊 / 天泵 / 随车吊 / 地泵 / 登高车 / 其他）；
--   - legend_type=ROAD：绑定道路状态（FULL 全幅 / HALF 半幅 / FREE 不占道 / CONFLICT 占道冲突）；
--   - name / color / shape / enabled / sort_no 控制图例名称、颜色、形状与启停。
--
-- 说明：
--   - 移动端通过 /api/meta（及 /api/map/overview-bundle 附带的 meta）读取启用中的图例；
--   - 同一绑定对象同时最多一条启用图例（服务层校验，停用后可用新图例替换）；
--   - 脚本幂等（CREATE TABLE IF NOT EXISTS / INSERT IGNORE），可重复执行。
-- =============================================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS map_legend (
    id BIGINT NOT NULL AUTO_INCREMENT,
    legend_type VARCHAR(16) NOT NULL DEFAULT 'VEHICLE',
    name VARCHAR(32) NOT NULL,
    color VARCHAR(16) NOT NULL DEFAULT '#6b7785',
    shape VARCHAR(16) NOT NULL DEFAULT 'square',
    vehicle_type VARCHAR(32) NULL,
    road_tone VARCHAR(16) NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    sort_no INT NOT NULL DEFAULT 0,
    enabled TINYINT(1) NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uk_map_legend_type_name (legend_type, name),
    KEY idx_map_legend_enabled (enabled),
    KEY idx_map_legend_vehicle (legend_type, vehicle_type),
    KEY idx_map_legend_road_tone (legend_type, road_tone)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

-- 默认图例：与移动端内置口径一致（车辆 6 类 + 道路状态 4 类）
INSERT IGNORE INTO map_legend
    (legend_type, name, color, shape, vehicle_type, road_tone, description, sort_no, enabled)
VALUES
    ('VEHICLE', '汽车吊', '#1d4ed8', 'square', '汽车吊', NULL, '汽车吊车型图例与地图点位样式', 10, 1),
    ('VEHICLE', '天泵', '#0284c7', 'circle', '天泵', NULL, '天泵车型图例与地图点位样式', 20, 1),
    ('VEHICLE', '随车吊', '#059669', 'diamond', '随车吊', NULL, '随车吊车型图例与地图点位样式', 30, 1),
    ('VEHICLE', '地泵', '#7c3aed', 'triangle', '地泵', NULL, '地泵车型图例与地图点位样式', 40, 1),
    ('VEHICLE', '登高车', '#c026d3', 'star', '登高车', NULL, '登高车车型图例与地图点位样式', 50, 1),
    ('VEHICLE', '其他', '#6b7785', 'target', '其他', NULL, '未登记或历史车型的兜底图例', 60, 1),
    ('ROAD', '全幅', '#e23b3b', 'circle', NULL, 'FULL', '全幅占道路段高亮色', 10, 1),
    ('ROAD', '半幅', '#f0b429', 'circle', NULL, 'HALF', '半幅占道路段高亮色', 20, 1),
    ('ROAD', '不占道', '#2fa36b', 'circle', NULL, 'FREE', '未占道路段底色', 30, 1),
    ('ROAD', '占道冲突', '#7a45d6', 'circle', NULL, 'CONFLICT', '冲突占道路段高亮色', 40, 1);
