-- =============================================================================
-- V17 流程节点单据状态配置
--
-- 为流程节点补充审批前状态与按审批结果区分的审批后状态：
--   before_status   审批前状态（进入该节点时单据所处的状态）
--   approve_status  审批通过后状态（节点通过 / 提交成功后单据转到的状态）
--   reject_status   驳回后状态（审批驳回后单据转到的状态）
--
-- 状态取值沿用 occupy_application.status 的五个枚举：
--   DRAFT（草稿）/ PENDING（待审批）/ SITE_PENDING（预审批）/
--   APPROVED（已审批）/ REJECTED（已驳回）。
--
-- 内置节点按现有审批状态机回填，升级后行为与升级前一致：
--   SUBMIT          DRAFT        → PENDING       （驳回 REJECTED）
--   AREA_APPROVAL   PENDING      → SITE_PENDING  （驳回 REJECTED）
--   SITE_APPROVAL   SITE_PENDING → APPROVED      （驳回 REJECTED）
-- 扩展节点按节点类型回填默认值，可在管理台「流程节点管理」中继续调整。
--
-- 注意：ALTER TABLE 非幂等，迁移脚本按 Flyway 版本顺序仅执行一次。
-- =============================================================================

SET NAMES utf8mb4;

ALTER TABLE process_node
    ADD COLUMN before_status VARCHAR(24) NOT NULL DEFAULT '' AFTER node_type,
    ADD COLUMN approve_status VARCHAR(24) NOT NULL DEFAULT '' AFTER before_status,
    ADD COLUMN reject_status VARCHAR(24) NOT NULL DEFAULT '' AFTER approve_status;

-- 1. 三个内置节点按原审批状态机回填 ---------------------------------------------
UPDATE process_node
SET before_status = 'DRAFT', approve_status = 'PENDING', reject_status = 'REJECTED'
WHERE node_key = 'SUBMIT';

UPDATE process_node
SET before_status = 'PENDING', approve_status = 'SITE_PENDING', reject_status = 'REJECTED'
WHERE node_key = 'AREA_APPROVAL';

UPDATE process_node
SET before_status = 'SITE_PENDING', approve_status = 'APPROVED', reject_status = 'REJECTED'
WHERE node_key = 'SITE_APPROVAL';

-- 2. 扩展节点按节点类型补默认值（提交节点：草稿 → 待审批；审批节点：待审批 → 预审批） --
UPDATE process_node
SET before_status = 'DRAFT', approve_status = 'PENDING', reject_status = 'REJECTED'
WHERE node_key NOT IN ('SUBMIT', 'AREA_APPROVAL', 'SITE_APPROVAL')
  AND node_type IN ('SUBMIT', 'NOTIFY')
  AND before_status = '';

UPDATE process_node
SET before_status = 'PENDING', approve_status = 'SITE_PENDING', reject_status = 'REJECTED'
WHERE node_key NOT IN ('SUBMIT', 'AREA_APPROVAL', 'SITE_APPROVAL')
  AND node_type NOT IN ('SUBMIT', 'NOTIFY')
  AND before_status = '';
