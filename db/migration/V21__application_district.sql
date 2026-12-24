-- =============================================================================
-- V21 申请单记录「占道区域」并支撑片区经理按区域审批
--
-- 1. occupy_application 增加 district_id（road_district.id，可空）：
--    - 移动端新建占道申请选择 A/B/C/D 区域后随单保存；
--    - 申请详情 / 审批详情在「申请原因」下展示占道区域；
--    - 片区经理只能查看 / 审批自己绑定片区内（district_id 命中）的申请单；
--    - 历史单据 district_id 为空时继续按首段道路归属兜底，保持兼容。
-- 2. 为 district_id 建索引，片区经理列表按区域过滤更稳定。
-- 脚本幂等：列 / 索引已存在时跳过。
-- =============================================================================

SET NAMES utf8mb4;

SET @has_col := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'occupy_application' AND COLUMN_NAME = 'district_id'
);
SET @sql := IF(@has_col = 0,
  'ALTER TABLE occupy_application ADD COLUMN district_id BIGINT NULL COMMENT ''占道区域（road_district.id）'' AFTER purpose',
  'SELECT 1');
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @has_idx := (
  SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'occupy_application' AND INDEX_NAME = 'idx_occupy_application_district'
);
SET @sql := IF(@has_idx = 0,
  'ALTER TABLE occupy_application ADD INDEX idx_occupy_application_district (district_id)',
  'SELECT 1');
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
