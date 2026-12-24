-- =============================================================================
-- V18 自定义角色
--
-- 在 sys_role 上补充 base_role（基础角色）：
--   - 内置角色（LABOR / AREA_MANAGER / MANAGER）base_role 指向自身；
--   - 自定义角色新增时选择一个基础角色，决定登录入口、审批环节与接口权限口径，
--     功能权限仍按角色自身的 sys_role_permission 配置；
--   - 自定义角色可删除（内置角色不可删除），删除时级联清理角色权限；仍有账号或
--     流程节点引用时由服务层拦截，避免破坏登录与审批链路。
-- =============================================================================

SET NAMES utf8mb4;

ALTER TABLE sys_role
    ADD COLUMN base_role VARCHAR(16) NOT NULL DEFAULT 'LABOR' AFTER description,
    ADD KEY idx_sys_role_base_role (base_role);

UPDATE sys_role
   SET base_role = code
 WHERE code IN ('LABOR', 'AREA_MANAGER', 'MANAGER');
