-- V10 申请单位四字别名
--
-- 要求：申请单位名称统一转换为四个字的别名，别名全局唯一、彼此可区分，并持久化。
-- 别名独立存放在 unit_short 字段，applicant_unit 仍保存完整单位全称，不做覆盖。
-- 同一单位名称的多张单据共用同一别名；不同单位名称得到不同别名。

UPDATE occupy_application
SET unit_short = CASE
    WHEN applicant_unit LIKE '%中建三局钢构%' THEN '三局钢构'
    WHEN applicant_unit LIKE '%中建三局安装%' THEN '三局安装'
    WHEN applicant_unit LIKE '%中建三局劳务%' THEN '三局劳务'
    WHEN applicant_unit LIKE '%中建三局%'   THEN '中建三局'
    WHEN applicant_unit LIKE '%浙江建工%'   THEN '浙江建工'
    WHEN applicant_unit LIKE '%上海宝冶%'   THEN '上海宝冶'
    WHEN applicant_unit LIKE '%江苏南通%'   THEN '南通劳务'
    WHEN applicant_unit LIKE '%华西屋面%'   THEN '华西屋面'
    WHEN applicant_unit LIKE '%广东电白%'   THEN '广东电白'
    WHEN applicant_unit LIKE '%安徽送变电%' THEN '安徽送变'
    WHEN applicant_unit LIKE '%场保部%'     THEN '场保部门'
    ELSE LEFT(TRIM(applicant_unit), 4)
END;
