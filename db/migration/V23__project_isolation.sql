-- =============================================================================
-- V23 多项目隔离（管理台 / 移动端按项目区分）
--
-- 背景：管理台与移动端接入项目配置（发布包 config/projects.json），默认项目为
-- 武汉楚能二期（code=chuneng2，移动端展示名“武汉储能二期”）。为支持切换项目后
-- 展示内容、业务数据与操作范围都只对应当前项目，需要给所有业务/配置数据加项目标识。
--
-- 设计：
--   - 现有数据全部归属默认项目 chuneng2（列默认值即默认项目标识）；
--   - 项目本身（标识、名称、默认归属、移动端关联、功能入口）由配置文件维护，
--     后续新增项目补充配置即可，无需再改表结构；
--   - 账号、道路、申请单、片区、图例、流程节点、地图快照与更新记录、原因历史
--     按 project_code 隔离；子表（路段/车辆/安全措施/记录/投诉照片/片区范围与账号绑定）
--     通过父表 id 归组天然隔离；
--   - 角色与权限目录（sys_role / sys_permission / sys_role_permission）作为平台级
--     基础能力保持全局共享；账号授权 sys_user_permission 跟随账号归属项目。
--
-- 脚本幂等：列 / 索引存在时跳过。
-- =============================================================================

SET NAMES utf8mb4;

-- 1. 为各表增加 project_code 列（默认 chuneng2） ---------------------------------
SET @default_project := 'chuneng2';

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE sys_user ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id, ADD KEY idx_sys_user_project (project_code, role, enabled)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sys_user' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE road ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER feature_id, ADD KEY idx_road_project (project_code, sort_no)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'road' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE occupy_application ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id, ADD KEY idx_app_project (project_code, status, apply_date)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'occupy_application' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE road_district ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'road_district' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE area_manager_road ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER feature_id, ADD KEY idx_area_manager_road_project (project_code, user_id)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'area_manager_road' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE complaint ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id, ADD KEY idx_complaint_project (project_code, created_at)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'complaint' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE map_legend ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id, ADD KEY idx_map_legend_project (project_code, enabled)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'map_legend' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE process_node ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'process_node' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE map_snapshot ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id, ADD KEY idx_map_snapshot_project (project_code, system_code, is_current)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'map_snapshot' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE map_sync_record ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id, ADD KEY idx_map_sync_project (project_code, started_at)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'map_sync_record' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE user_reason_history ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id, ADD KEY idx_reason_history_project (project_code, user_id, used_at)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'user_reason_history' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE site_map ADD COLUMN project_code VARCHAR(64) NOT NULL DEFAULT ''chuneng2'' AFTER id',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'site_map' AND COLUMN_NAME = 'project_code');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 2. 唯一约束改为「项目内唯一」 -------------------------------------------------

-- 2.1 道路片区：同一项目内名称唯一
SET @sql := (SELECT IF(COUNT(*) > 0,
  'ALTER TABLE road_district DROP INDEX uk_road_district_name', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'road_district' AND INDEX_NAME = 'uk_road_district_name');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE road_district ADD UNIQUE KEY uk_road_district_project_name (project_code, name)', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'road_district' AND INDEX_NAME = 'uk_road_district_project_name');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 2.2 图例：项目内同类型名称唯一
SET @sql := (SELECT IF(COUNT(*) > 0,
  'ALTER TABLE map_legend DROP INDEX uk_map_legend_type_name', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'map_legend' AND INDEX_NAME = 'uk_map_legend_type_name');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE map_legend ADD UNIQUE KEY uk_map_legend_project_type_name (project_code, legend_type, name)', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'map_legend' AND INDEX_NAME = 'uk_map_legend_project_type_name');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 2.3 流程节点：项目内 node_key 唯一（各项目都可有 SUBMIT / AREA_APPROVAL / SITE_APPROVAL）
SET @sql := (SELECT IF(COUNT(*) > 0,
  'ALTER TABLE process_node DROP INDEX uk_process_node_key', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'process_node' AND INDEX_NAME = 'uk_process_node_key');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE process_node ADD UNIQUE KEY uk_process_node_project_key (project_code, node_key)', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'process_node' AND INDEX_NAME = 'uk_process_node_project_key');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 2.4 申请原因历史：项目内用户 + 原因唯一
SET @sql := (SELECT IF(COUNT(*) > 0,
  'ALTER TABLE user_reason_history DROP INDEX uk_reason_history_user_reason', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'user_reason_history' AND INDEX_NAME = 'uk_reason_history_user_reason');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE user_reason_history ADD UNIQUE KEY uk_reason_history_project_user_reason (project_code, user_id, reason)', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'user_reason_history' AND INDEX_NAME = 'uk_reason_history_project_user_reason');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 2.5 账号：项目内账号唯一（不同项目都可以使用相同的常用账号名） ----------------
SET @sql := (SELECT IF(COUNT(*) > 0,
  'ALTER TABLE sys_user DROP INDEX uk_sys_user_account', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sys_user' AND INDEX_NAME = 'uk_sys_user_account');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE sys_user ADD UNIQUE KEY uk_sys_user_project_account (project_code, account)', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sys_user' AND INDEX_NAME = 'uk_sys_user_project_account');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 2.6 道路：项目内 feature_id 唯一（不同项目可接入各自地图源，feature_id 可重复）
--     先释放路段表到道路表的外键，改完复合主键后再按 (feature_id) 索引恢复。
SET @needRoadPK := (SELECT COUNT(*) = 0
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'road'
    AND INDEX_NAME = 'PRIMARY' AND COLUMN_NAME = 'project_code');
SET @sql := (SELECT IF(@needRoadPK AND COUNT(*) > 0,
  'ALTER TABLE occupy_segment DROP FOREIGN KEY fk_seg_road', 'SELECT 1')
  FROM information_schema.TABLE_CONSTRAINTS
  WHERE CONSTRAINT_SCHEMA = DATABASE() AND TABLE_NAME = 'occupy_segment' AND CONSTRAINT_NAME = 'fk_seg_road');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(@needRoadPK,
  'ALTER TABLE road DROP PRIMARY KEY, ADD PRIMARY KEY (project_code, feature_id)', 'SELECT 1'));
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE road ADD KEY idx_road_feature (feature_id)', 'SELECT 1')
  FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'road' AND INDEX_NAME = 'idx_road_feature');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE occupy_segment ADD CONSTRAINT fk_seg_road FOREIGN KEY (feature_id) REFERENCES road (feature_id)', 'SELECT 1')
  FROM information_schema.TABLE_CONSTRAINTS
  WHERE CONSTRAINT_SCHEMA = DATABASE() AND TABLE_NAME = 'occupy_segment' AND CONSTRAINT_NAME = 'fk_seg_road');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 3. 存量数据归属默认项目 --------------------------------------------------------
UPDATE site_map SET project_code = @default_project WHERE project_code = '' OR project_code IS NULL;
