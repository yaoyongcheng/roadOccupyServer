-- =============================================================================
-- V12 片区经理管辖道路范围
--
-- 片区经理（role = AREA_MANAGER）在「占道审批」列表中只能看到与自己管辖道路
-- 关联的申请单。这里按 sys_user.account 维护其负责的场内道路 feature_id；
-- 道路名存在历史重复记录（如 5#PACK车间西路）时一并纳入，避免旧数据漏配。
-- 场保部（MANAGER）不读取此表，仍可查看全部；实时地图 / 占道总图不受影响。
-- =============================================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS area_manager_road (
    user_id BIGINT NOT NULL,
    feature_id VARCHAR(32) NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, feature_id),
    CONSTRAINT fk_area_manager_road_user FOREIGN KEY (user_id) REFERENCES sys_user (id) ON DELETE CASCADE
);
CREATE INDEX idx_area_manager_road_feature ON area_manager_road (feature_id);

-- 片区经理1：4#动力电芯车间西路1/2/3、4#危废库北路、4#危废库南路
INSERT IGNORE INTO area_manager_road (user_id, feature_id)
SELECT u.id, r.feature_id
FROM sys_user u
JOIN road r ON r.name IN (
    '4#动力电芯车间西路1', '4#动力电芯车间西路2', '4#动力电芯车间西路3',
    '4#危废库北路', '4#危废库南路'
)
WHERE u.account = 'area1';

-- 片区经理2：5#储能电芯车间北路4/3、南路5/4、4#动力电芯车间东路、5#储能电芯车间东路1/2
INSERT IGNORE INTO area_manager_road (user_id, feature_id)
SELECT u.id, r.feature_id
FROM sys_user u
JOIN road r ON r.name IN (
    '5#储能电芯车间北路4', '5#储能电芯车间北路3',
    '5#储能电芯车间南路5', '5#储能电芯车间南路4',
    '4#动力电芯车间东路',
    '5#储能电芯车间东路1', '5#储能电芯车间东路2'
)
WHERE u.account = 'area2';

-- 片区经理3：5#储能电芯车间北路2、6#储能电芯车间西路1/2、5#结构件库北路、5#储能电芯车间南路3
INSERT IGNORE INTO area_manager_road (user_id, feature_id)
SELECT u.id, r.feature_id
FROM sys_user u
JOIN road r ON r.name IN (
    '5#储能电芯车间北路2', '6#储能电芯车间西路1', '6#储能电芯车间西路2',
    '5#结构件库北路', '5#储能电芯车间南路3'
)
WHERE u.account = 'area3';

-- 片区经理4：5#储能电芯车间北路1、6#储能电芯车间东路1/2、5#储能电芯车间南路2/1、
--           办公楼南路1/2、5#PACK车间西路
INSERT IGNORE INTO area_manager_road (user_id, feature_id)
SELECT u.id, r.feature_id
FROM sys_user u
JOIN road r ON r.name IN (
    '5#储能电芯车间北路1',
    '6#储能电芯车间东路1', '6#储能电芯车间东路2',
    '5#储能电芯车间南路2', '5#储能电芯车间南路1',
    '办公楼南路1', '办公楼南路2',
    '5#PACK车间西路'
)
WHERE u.account = 'area4';
