-- =============================================================================
-- V20 A/B/C/D 四区域划片与片区经理管理范围
--
-- 规则（依据地图区域线框与道路空间位置）：
--   - 片区经理1 / 2 / 3 / 4 依次负责 A / B / C / D 区；
--   - 单区域道路只归属所在区域；位于两个区域交界处的道路可同时归属相邻两个区域，
--     每个归属区域的片区经理均可管理该道路上的申请单；
--   - A / B / C / D 使用不同颜色在地图与列表中标识。
--
-- 道路总量 26 条，其中 9 条交界道路双挂载，共 35 条区域—道路归属关系：
--   A+B：L4465 / L4520 / L4531 / L4532
--   B+C：L4529 / L4470 / L4533
--   C+D：L4536 / L4509
--
-- 脚本幂等：先移除 A/B/C/D 四个区域旧的道路与账号绑定，再按本规则重新写入。
-- =============================================================================

SET NAMES utf8mb4;

-- 1. 将 V16 初始化的「片区经理N负责片区」更名为 A/B/C/D 区；不存在时补建 --------
UPDATE road_district SET name = 'A区' WHERE name = '片区经理1负责片区';
UPDATE road_district SET name = 'B区' WHERE name = '片区经理2负责片区';
UPDATE road_district SET name = 'C区' WHERE name = '片区经理3负责片区';
UPDATE road_district SET name = 'D区' WHERE name = '片区经理4负责片区';

INSERT IGNORE INTO road_district (name, description, color, created_at, updated_at) VALUES
('A区', '片区经理1负责：A 区域道路（含 A/B 交界共用道路）', '#1F2937', NOW(), NOW()),
('B区', '片区经理2负责：B 区域道路（含 A/B、B/C 交界共用道路）', '#65A30D', NOW(), NOW()),
('C区', '片区经理3负责：C 区域道路（含 B/C、C/D 交界共用道路）', '#E11D48', NOW(), NOW()),
('D区', '片区经理4负责：D 区域道路（含 C/D 交界共用道路）', '#F59E0B', NOW(), NOW());

UPDATE road_district SET description = '片区经理1负责：A 区域道路（含 A/B 交界共用道路）', color = '#1F2937' WHERE name = 'A区';
UPDATE road_district SET description = '片区经理2负责：B 区域道路（含 A/B、B/C 交界共用道路）', color = '#65A30D' WHERE name = 'B区';
UPDATE road_district SET description = '片区经理3负责：C 区域道路（含 B/C、C/D 交界共用道路）', color = '#E11D48' WHERE name = 'C区';
UPDATE road_district SET description = '片区经理4负责：D 区域道路（含 C/D 交界共用道路）', color = '#F59E0B' WHERE name = 'D区';

-- 2. 清理四个区域旧的道路范围与账号绑定 ----------------------------------------
DELETE rdr FROM road_district_road rdr
JOIN road_district d ON d.id = rdr.district_id
WHERE d.name IN ('A区', 'B区', 'C区', 'D区');

DELETE rdu FROM road_district_user rdu
JOIN road_district d ON d.id = rdu.district_id
WHERE d.name IN ('A区', 'B区', 'C区', 'D区');

-- 3. 绑定片区经理 1~4 账号 -----------------------------------------------------
INSERT INTO road_district_user (district_id, user_id, created_at)
SELECT d.id, u.id, NOW()
FROM road_district d
JOIN sys_user u ON u.account = 'a1'
WHERE d.name = 'A区';

INSERT INTO road_district_user (district_id, user_id, created_at)
SELECT d.id, u.id, NOW()
FROM road_district d
JOIN sys_user u ON u.account = 'a2'
WHERE d.name = 'B区';

INSERT INTO road_district_user (district_id, user_id, created_at)
SELECT d.id, u.id, NOW()
FROM road_district d
JOIN sys_user u ON u.account = 'a3'
WHERE d.name = 'C区';

INSERT INTO road_district_user (district_id, user_id, created_at)
SELECT d.id, u.id, NOW()
FROM road_district d
JOIN sys_user u ON u.account = 'a4'
WHERE d.name = 'D区';

-- 4. A 区道路：4 条 A/B 交界共用 + 7 条仅 A ------------------------------------
INSERT INTO road_district_road (district_id, feature_id, created_at)
SELECT d.id, r.feature_id, NOW()
FROM road_district d
JOIN road r ON r.feature_id IN (
    'L4465', 'L4520', 'L4531', 'L4532',
    'L4528', 'L4519', 'L4483', 'L4486', 'L4461', 'L4462', 'L4498'
)
WHERE d.name = 'A区';

-- 5. B 区道路：4 条 A/B 交界 + 3 条 B/C 交界 + 2 条仅 B ------------------------
INSERT INTO road_district_road (district_id, feature_id, created_at)
SELECT d.id, r.feature_id, NOW()
FROM road_district d
JOIN road r ON r.feature_id IN (
    'L4465', 'L4520', 'L4531', 'L4532',
    'L4529', 'L4470', 'L4533',
    'L4530', 'L4499'
)
WHERE d.name = 'B区';

-- 6. C 区道路：3 条 B/C 交界 + 2 条 C/D 交界 + 4 条仅 C ------------------------
INSERT INTO road_district_road (district_id, feature_id, created_at)
SELECT d.id, r.feature_id, NOW()
FROM road_district d
JOIN road r ON r.feature_id IN (
    'L4529', 'L4470', 'L4533',
    'L4536', 'L4509',
    'L4534', 'L4535', 'L4500', 'L4505'
)
WHERE d.name = 'C区';

-- 7. D 区道路：2 条 C/D 交界 + 4 条仅 D ----------------------------------------
INSERT INTO road_district_road (district_id, feature_id, created_at)
SELECT d.id, r.feature_id, NOW()
FROM road_district d
JOIN road r ON r.feature_id IN (
    'L4536', 'L4509',
    'L4541', 'L4540', 'L4539', 'L4538'
)
WHERE d.name = 'D区';
