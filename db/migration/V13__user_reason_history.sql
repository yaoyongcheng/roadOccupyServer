-- =============================================================================
-- V13 用户申请原因历史
--
-- 每个用户维护最近使用的申请原因（最多 5 条，按最新使用时间倒序）。
-- 保存 / 提交申请时由后端自动写入；换浏览器或设备登录同一账号仍可读取。
-- =============================================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS user_reason_history (
    id BIGINT NOT NULL AUTO_INCREMENT,
    user_id BIGINT NOT NULL,
    reason VARCHAR(500) NOT NULL,
    used_at DATETIME(3) NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    CONSTRAINT fk_reason_history_user FOREIGN KEY (user_id) REFERENCES sys_user (id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX uk_reason_history_user_reason ON user_reason_history (user_id, reason);
CREATE INDEX idx_reason_history_user_used ON user_reason_history (user_id, used_at);
