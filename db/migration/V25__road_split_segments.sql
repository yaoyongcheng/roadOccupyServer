-- =============================================================================
-- V25 跨片区道路按片区边界打断为多段（每段只归属一个片区、名称保持不变）
--
-- 背景：划片区管理中一条道路跨多个片区时，原来通过「同一 feature_id 同时挂到
-- 多个片区」实现多归属（角标 A+B+C+D），片区经理与占道申请都会把整条路当成
-- 多个片区共管，粒度过粗。现在改为在「立即更新地图」重算片区道路时，按片区
-- 边界把跨片区道路打断成多段：
--   - 每段在 road 表独立成一条记录（feature_id = 原 feature_id + "-" + 段序号），
--     name / area / 道路属性沿用原道路（名称与数据库中原道路完全一致）；
--   - 每段只归属一个片区（road_district_road 中一个 feature_id 只出现一次）；
--   - 原道路记录保留（历史申请单的 occupy_segment.feature_id 外键仍指向它）。
--
-- 本脚本：
--   1. road 表增加 parent_feature_id（分段所属原始道路）与 segment_no（段序号）；
--   2. 增加 (project_code, parent_feature_id) 索引便于按原始道路读取分段。
--
-- 脚本幂等：列 / 索引存在时跳过。
-- =============================================================================

SET NAMES utf8mb4;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE road ADD COLUMN parent_feature_id VARCHAR(32) NOT NULL DEFAULT '''' COMMENT ''分段道路所属原始道路 feature_id；空表示原始道路'' AFTER feature_id, ADD KEY idx_road_parent (project_code, parent_feature_id)',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'road' AND COLUMN_NAME = 'parent_feature_id');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @sql := (SELECT IF(COUNT(*) = 0,
  'ALTER TABLE road ADD COLUMN segment_no INT NOT NULL DEFAULT 0 COMMENT ''分段序号（从 1 开始，按原道路走向）；0 表示原始道路'' AFTER parent_feature_id',
  'SELECT 1') FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'road' AND COLUMN_NAME = 'segment_no');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;
