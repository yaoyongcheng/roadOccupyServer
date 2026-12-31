-- =============================================================================
-- V24 片区边界多边形与「地图更新后道路范围自动重算」
--
-- 背景：管理台「划片区管理」的 A/B/C/D 四区边界（之前在地图上画好的片区，
-- 区域内的建筑物 / 地块不变）原本只写死在前端 REGION_SHAPES 里，片区与道路的
-- 归属关系（road_district_road）是 V20 按旧地图的 feature_id 手工维护的。
-- 源系统更新地图后道路会新增 / 合并 / 改 id，旧 feature_id 在新快照中已不存在，
-- 片区道路着色、片区经理可见范围、移动端占道区域校验都会随之失效。
--
-- 本脚本：
--   1. road_district 增加 region_json（片区边界多边形，项目地图坐标 [[x,y],...]）；
--      片区边界不随地图更新变化，仅用于地图更新后按最新地图道路重算道路范围。
--   2. 为既有 A/B/C/D 四区回填与前端一致的边界多边形（幂等，已有值不覆盖）。
--
-- 道路范围重算由后端在「立即更新地图」同步成功时执行：
--   道路位于片区边界内（或沿边界）的长度达到阈值 → 归属该片区；
--   一条道路可同时归属多个片区（交界 / 跨区道路）。
-- =============================================================================

SET NAMES utf8mb4;

-- 1. 片区边界多边形列 ---------------------------------------------------------
SET @has_col := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'road_district' AND COLUMN_NAME = 'region_json'
);
SET @sql := IF(@has_col = 0,
  'ALTER TABLE road_district ADD COLUMN region_json TEXT NULL COMMENT ''片区边界多边形 [[x,y],...]，地图更新后按它重算片区道路范围'' AFTER color',
  'SELECT 1');
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- 2. 回填 A/B/C/D 四区边界（与前端 REGION_SHAPES 一致，仅空值回填） -------------
UPDATE road_district SET region_json = '[[-20,14],[99,14],[99,256.5],[154,256.5],[154,266.5],[198,266.5],[198,303],[65,303],[-20,280]]'
WHERE name = 'A区' AND (region_json IS NULL OR region_json = '');

UPDATE road_district SET region_json = '[[99,14],[154,14],[154,143],[196,143],[196,266.5],[154,266.5],[154,256.5],[99,256.5]]'
WHERE name = 'B区' AND (region_json IS NULL OR region_json = '');

-- C 区边界在既有线框基础上向下延伸，把「5#成品仓库」（x201~248.4，y254.4~289.7）
-- 及其南侧/东侧道路（成品仓库南路、6#成品仓库西路）一并纳入 C 区范围。
UPDATE road_district SET region_json = '[[154,14],[243,14],[247,8],[259,-2],[266,4],[261,10],[253,17],[250,34],[250,252],[251,293],[196,293],[196,143],[154,143]]'
WHERE name = 'C区' AND (region_json IS NULL OR region_json = '');

UPDATE road_district SET region_json = '[[250,16],[258,14],[274,2],[285,16],[351,96],[408,213],[411,232],[404,245],[386,264],[359,281],[285,290],[265,290],[250,283]]'
WHERE name = 'D区' AND (region_json IS NULL OR region_json = '');
