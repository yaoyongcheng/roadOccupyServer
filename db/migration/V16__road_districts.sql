-- =============================================================================
-- V16 地图道路划片区管理
--
-- 在管理台「权限管理」中新增地图道路划片区管理能力：
--   road_district         道路片区（名称 / 说明 / 颜色）
--   road_district_road    片区包含的道路范围（feature_id → road.feature_id）
--   road_district_user    片区与片区经理账号的绑定关系
--
-- 同时补充 2 个权限点（district.view / district.manage）并把既有 V12
-- area_manager_road 的管辖道路迁移为初始片区（每名片区经理一个片区），
-- 保证升级后片区经理的列表可见范围与升级前一致。
--
-- 说明：
--   - 仅管理台超级管理员可维护片区；旧表 area_manager_road 保留作历史留痕；
--   - 同一道路只归属一个片区（服务层校验，跨片区共享请为同一片区绑定多个账号）；
--   - 脚本幂等（CREATE TABLE IF NOT EXISTS / INSERT IGNORE），可重复执行。
-- =============================================================================

SET NAMES utf8mb4;

-- 1. 道路片区 -----------------------------------------------------------------
CREATE TABLE IF NOT EXISTS road_district (
    id BIGINT NOT NULL AUTO_INCREMENT,
    name VARCHAR(64) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    color VARCHAR(16) NOT NULL DEFAULT '#3b7cff',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uk_road_district_name (name)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

-- 2. 片区道路范围 -------------------------------------------------------------
CREATE TABLE IF NOT EXISTS road_district_road (
    district_id BIGINT NOT NULL,
    feature_id VARCHAR(32) NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (district_id, feature_id),
    KEY idx_road_district_road_feature (feature_id),
    CONSTRAINT fk_road_district_road_district FOREIGN KEY (district_id) REFERENCES road_district (id) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

-- 3. 片区—账号绑定 ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS road_district_user (
    district_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (district_id, user_id),
    KEY idx_road_district_user_user (user_id),
    CONSTRAINT fk_road_district_user_district FOREIGN KEY (district_id) REFERENCES road_district (id) ON DELETE CASCADE,
    CONSTRAINT fk_road_district_user_user FOREIGN KEY (user_id) REFERENCES sys_user (id) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

-- 4. 权限点（管理台权限目录：地图道路划片区管理） ------------------------------
INSERT IGNORE INTO sys_permission (code, module_code, module_name, name, description, sort_no) VALUES
('district.view',   'district', '划片区管理', '查看道路片区', '查看道路片区、片区道路范围与账号绑定关系。', 15),
('district.manage', 'district', '划片区管理', '维护道路片区', '创建、编辑、删除道路片区，调整片区道路范围与账号绑定。', 16);

-- 场保部管理员默认拥有全部管理台权限；劳务 / 片区经理不默认授予管理端权限
INSERT IGNORE INTO sys_role_permission (role_code, permission_code)
SELECT 'MANAGER', code FROM sys_permission WHERE code IN ('district.view', 'district.manage');

-- 5. 既有片区经理管辖道路 → 初始片区（每名片区经理一个片区，绑定本人并继承道路） --
INSERT IGNORE INTO road_district (name, description, color, created_at, updated_at)
SELECT CONCAT(u.name, '负责片区'), '由既有片区经理管辖道路数据初始化，可在划片区管理中调整到其他片区', '#3b7cff', NOW(), NOW()
FROM sys_user u
WHERE u.role = 'AREA_MANAGER'
  AND EXISTS (SELECT 1 FROM area_manager_road amr WHERE amr.user_id = u.id);

INSERT IGNORE INTO road_district_user (district_id, user_id, created_at)
SELECT d.id, u.id, NOW()
FROM road_district d
JOIN sys_user u ON d.name = CONCAT(u.name, '负责片区')
WHERE u.role = 'AREA_MANAGER'
  AND EXISTS (SELECT 1 FROM area_manager_road amr WHERE amr.user_id = u.id);

INSERT IGNORE INTO road_district_road (district_id, feature_id, created_at)
SELECT d.id, amr.feature_id, NOW()
FROM road_district d
JOIN sys_user u ON d.name = CONCAT(u.name, '负责片区')
JOIN area_manager_road amr ON amr.user_id = u.id
WHERE u.role = 'AREA_MANAGER';
