-- =============================================================================
-- 水平交通临时占道综合管理系统 V8：片区经理 + 场保部两级审批
--
-- 背景（对齐设计稿申请表「片区经理 / 场保部」两栏与详情页审批记录）：
--   1) 审批由原来的一级（场保部）拆成两级：片区经理先批，通过后转场保部；
--      任一级驳回都直接结束流程。
--   2) 申请表新增片区经理审批字段，与原有场保部审批字段并存，
--      两级各自记录审批人、部门、时间、意见与动作。
--   3) 状态新增 SITE_PENDING：片区经理已通过、等待场保部审批。
--      存量 PENDING 单据保持不变，视为仍在等待片区经理审批。
--   4) 新增片区经理角色（AREA_MANAGER）与演示账号 area / 1，
--      姓名、单位上线前请改成实际负责人。
-- =============================================================================

-- 客户端连接按 utf8mb4 解释，否则种子里的中文会写成乱码
SET NAMES utf8mb4;

ALTER TABLE occupy_application
    ADD COLUMN area_approver_id BIGINT NULL AFTER submitted_at,
    ADD COLUMN area_approver_name VARCHAR(64) NULL AFTER area_approver_id,
    ADD COLUMN area_approver_dept VARCHAR(128) NULL AFTER area_approver_name,
    ADD COLUMN area_approved_at DATETIME NULL AFTER area_approver_dept,
    ADD COLUMN area_opinion VARCHAR(500) NULL AFTER area_approved_at,
    ADD COLUMN area_action VARCHAR(24) NULL AFTER area_opinion,
    ADD CONSTRAINT fk_app_area_approver FOREIGN KEY (area_approver_id) REFERENCES sys_user (id);

CREATE INDEX idx_app_area_approver ON occupy_application (area_approver_id);

-- 片区经理演示账号：密码同其它演示账号（1）
INSERT IGNORE INTO sys_user
    (id, account, password_hash, name, unit, phone, title, role, enabled, created_at, updated_at)
VALUES
    (9, 'area', '$2a$10$1rvAhmRfG51lXGDWPpyEEuHI/dQy4YE/Xs3WXCT2wu7bEU046mHGu',
     '片区经理', '片区经理', '13900003333', '片区经理', 'AREA_MANAGER', TRUE, NOW(), NOW());
