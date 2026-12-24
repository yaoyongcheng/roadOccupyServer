-- =============================================================================
-- V22 劳务分包可查看占道总图（管理台权限配置同步）
--
-- 移动端已开放「劳务分包（含通用分包）只读查看占道总图」：
--   - 路由 /map 对 LABOR 角色开放，页内写操作仍由页面与接口按角色收口；
--   - 管理台「权限管理」同步为内置劳务分包角色补充 map.overview（查看占道总图），
--     并同步到以 LABOR 为基础角色的既有自定义角色，保证管理台授权展示与移动端可见性一致；
--   - 同步更新权限目录与内置劳务分包角色说明，标明「只读查看」口径；
--   - 片区经理 / 场保部管理员权限与原有配置流程保持不变。
-- 幂等（INSERT IGNORE / 定向 UPDATE），可重复执行。
-- =============================================================================

SET NAMES utf8mb4;

-- 1. 内置劳务分包角色补充占道总图查看权限 --------------------------------
INSERT IGNORE INTO sys_role_permission (role_code, permission_code) VALUES
('LABOR', 'map.overview');

-- 2. 既有以劳务分包为基础角色的自定义角色同步补充 --------------------------
INSERT IGNORE INTO sys_role_permission (role_code, permission_code)
SELECT r.code, 'map.overview'
FROM sys_role r
WHERE r.base_role = 'LABOR'
  AND r.code <> 'LABOR';

-- 3. 权限目录说明：沿用 map.overview / 「查看占道总图」既有命名口径 ----------
UPDATE sys_permission
   SET description = '查看指定日期的占道总图与审批汇总；劳务分包（含通用分包）只读查看，场保部可一键审批。'
 WHERE code = 'map.overview';

-- 4. 内置劳务分包角色说明同步补充「只读」口径 --------------------------------
UPDATE sys_role
   SET description = '提交占道申请，查看本人单据、实时地图与占道总图（只读）。'
 WHERE code = 'LABOR';
