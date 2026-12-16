-- V11 sys_user 单位四字别名
--
-- 要求：四字单位别名在 sys_user 中维护（unit_short 与 unit 全称并列，不覆盖 unit），
-- 作为单位别名的权威来源；新申请保存时同步把该别名写入 occupy_application.unit_short，
-- 页面气泡/列表/导出读取时优先取 sys_user.unit_short，缺失时回退到申请单上的副本。
-- 同一单位的多个账号共用同一别名；不同单位得到不同别名。

ALTER TABLE sys_user
    ADD COLUMN unit_short VARCHAR(32) NOT NULL DEFAULT '' AFTER unit;

UPDATE sys_user
SET unit_short = CASE
    WHEN unit LIKE '%中建三局钢构%' THEN '三局钢构'
    WHEN unit LIKE '%中建三局安装%' THEN '三局安装'
    WHEN unit LIKE '%中建三局劳务%' THEN '三局劳务'
    WHEN unit LIKE '%中建三局%'   THEN '中建三局'
    WHEN unit LIKE '%浙江建工%'   THEN '浙江建工'
    WHEN unit LIKE '%上海宝冶%'   THEN '上海宝冶'
    WHEN unit LIKE '%江苏南通%'   THEN '南通劳务'
    WHEN unit LIKE '%华西屋面%'   THEN '华西屋面'
    WHEN unit LIKE '%广东电白%'   THEN '广东电白'
    WHEN unit LIKE '%安徽送变电%' THEN '安徽送变'
    WHEN unit LIKE '%场保部%'     THEN '场保部门'
    WHEN TRIM(unit) = ''          THEN '申请单位'
    ELSE LEFT(TRIM(unit), 4)
END;

CREATE INDEX idx_sys_user_unit ON sys_user (unit);
