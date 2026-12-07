-- =============================================================================
-- 水平交通临时占道综合管理系统 V1：表结构
-- 目标库：MySQL 8.0（InnoDB / utf8mb4）
-- 说明：为兼容本地 H2 冒烟测试（MODE=MySQL），未使用 ENGINE、CHARSET、列注释等
--       MySQL 专有子句；字段含义见 docs/02-数据模型.md。
-- =============================================================================

-- 1. 用户 -------------------------------------------------------------------
CREATE TABLE sys_user (
    id BIGINT NOT NULL AUTO_INCREMENT,
    account VARCHAR(64) NOT NULL,
    password_hash VARCHAR(100) NOT NULL,
    name VARCHAR(64) NOT NULL,
    unit VARCHAR(128) NOT NULL,
    phone VARCHAR(32) NOT NULL,
    title VARCHAR(64) NOT NULL,
    role VARCHAR(16) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_sys_user_account ON sys_user (account);
CREATE INDEX idx_sys_user_role ON sys_user (role, enabled);

-- 2. 场内道路要素 ------------------------------------------------------------
CREATE TABLE road (
    feature_id VARCHAR(32) NOT NULL,
    name VARCHAR(128) NOT NULL,
    area VARCHAR(32) NOT NULL,
    road_type VARCHAR(16) NOT NULL DEFAULT 'ROAD',
    points_json VARCHAR(2000) NOT NULL,
    length_m DECIMAL(8, 1) NOT NULL,
    width_m DECIMAL(6, 1) NULL,
    allow_half BOOLEAN NOT NULL DEFAULT TRUE,
    sort_no INT NOT NULL DEFAULT 0,
    PRIMARY KEY (feature_id)
);
CREATE INDEX idx_road_area ON road (area, sort_no);

-- 3. 场内平面图元数据 --------------------------------------------------------
CREATE TABLE site_map (
    id BIGINT NOT NULL,
    version VARCHAR(32) NULL,
    project_name VARCHAR(128) NULL,
    generator VARCHAR(64) NULL,
    map_updated_at DATETIME NULL,
    base_kind VARCHAR(16) NULL,
    base_view_box VARCHAR(64) NULL,
    base_content TEXT NULL,
    PRIMARY KEY (id)
);

-- 4. 单号日流水 --------------------------------------------------------------
CREATE TABLE business_sequence (
    biz_date DATE NOT NULL,
    prefix VARCHAR(16) NOT NULL,
    current_value INT NOT NULL,
    PRIMARY KEY (biz_date)
);

-- 5. 占道申请单 --------------------------------------------------------------
CREATE TABLE occupy_application (
    id BIGINT NOT NULL AUTO_INCREMENT,
    code VARCHAR(32) NOT NULL,
    owner_id BIGINT NOT NULL,
    applicant_unit VARCHAR(128) NOT NULL,
    unit_short VARCHAR(32) NOT NULL,
    contact VARCHAR(64) NOT NULL,
    phone VARCHAR(32) NOT NULL,
    reason VARCHAR(500) NOT NULL,
    purpose VARCHAR(32) NOT NULL,
    apply_date DATE NOT NULL,
    start_time VARCHAR(5) NOT NULL,
    end_time VARCHAR(5) NOT NULL,
    default_occupy VARCHAR(8) NOT NULL,
    status VARCHAR(16) NOT NULL,
    source VARCHAR(16) NOT NULL,
    remark VARCHAR(500) NULL,
    submitted_at DATETIME NULL,
    approver_id BIGINT NULL,
    approver_name VARCHAR(64) NULL,
    approver_dept VARCHAR(128) NULL,
    approved_at DATETIME NULL,
    approval_opinion VARCHAR(500) NULL,
    approval_action VARCHAR(24) NULL,
    adjust_note VARCHAR(500) NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    PRIMARY KEY (id),
    CONSTRAINT fk_app_owner FOREIGN KEY (owner_id) REFERENCES sys_user (id),
    CONSTRAINT fk_app_approver FOREIGN KEY (approver_id) REFERENCES sys_user (id)
);
CREATE UNIQUE INDEX uk_app_code ON occupy_application (code);
CREATE INDEX idx_app_status_date ON occupy_application (status, apply_date);
CREATE INDEX idx_app_owner ON occupy_application (owner_id, updated_at);
CREATE INDEX idx_app_date ON occupy_application (apply_date, start_time);
CREATE INDEX idx_app_source ON occupy_application (source);

-- 6. 占道路段 ----------------------------------------------------------------
CREATE TABLE occupy_segment (
    id BIGINT NOT NULL AUTO_INCREMENT,
    application_id BIGINT NOT NULL,
    feature_id VARCHAR(32) NOT NULL,
    range_mode VARCHAR(16) NOT NULL,
    start_m INT NOT NULL,
    end_m INT NOT NULL,
    occupy_type VARCHAR(8) NOT NULL,
    sort_no INT NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    CONSTRAINT fk_seg_app FOREIGN KEY (application_id) REFERENCES occupy_application (id) ON DELETE CASCADE,
    CONSTRAINT fk_seg_road FOREIGN KEY (feature_id) REFERENCES road (feature_id)
);
CREATE INDEX idx_seg_app ON occupy_segment (application_id, sort_no);
CREATE INDEX idx_seg_feature ON occupy_segment (feature_id, occupy_type);

-- 7. 车辆设备 ----------------------------------------------------------------
CREATE TABLE occupy_vehicle (
    id BIGINT NOT NULL AUTO_INCREMENT,
    application_id BIGINT NOT NULL,
    vehicle_type VARCHAR(32) NOT NULL,
    quantity INT NOT NULL,
    note VARCHAR(64) NULL,
    sort_no INT NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    CONSTRAINT fk_vehicle_app FOREIGN KEY (application_id) REFERENCES occupy_application (id) ON DELETE CASCADE
);
CREATE INDEX idx_vehicle_app ON occupy_vehicle (application_id, sort_no);

-- 8. 安全措施 ----------------------------------------------------------------
CREATE TABLE occupy_safety (
    id BIGINT NOT NULL AUTO_INCREMENT,
    application_id BIGINT NOT NULL,
    measure VARCHAR(32) NOT NULL,
    sort_no INT NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    CONSTRAINT fk_safety_app FOREIGN KEY (application_id) REFERENCES occupy_application (id) ON DELETE CASCADE
);
-- 同一张单的安全措施由服务层去重；此处只建普通索引，
-- 避免「先插后删」的批处理顺序触发唯一键冲突。
CREATE INDEX idx_safety_app ON occupy_safety (application_id, sort_no);

-- 9. 处理记录 ----------------------------------------------------------------
CREATE TABLE application_history (
    id BIGINT NOT NULL AUTO_INCREMENT,
    application_id BIGINT NOT NULL,
    action VARCHAR(64) NOT NULL,
    operator_id BIGINT NULL,
    operator_name VARCHAR(64) NOT NULL,
    occurred_at DATETIME NOT NULL,
    changes_json VARCHAR(2000) NULL,
    PRIMARY KEY (id),
    CONSTRAINT fk_history_app FOREIGN KEY (application_id) REFERENCES occupy_application (id) ON DELETE CASCADE
);
CREATE INDEX idx_history_app ON application_history (application_id, occurred_at);

-- 10. 现场投诉 ---------------------------------------------------------------
CREATE TABLE complaint (
    id BIGINT NOT NULL AUTO_INCREMENT,
    application_id BIGINT NOT NULL,
    app_code VARCHAR(32) NOT NULL,
    owner_id BIGINT NOT NULL,
    applicant_unit VARCHAR(128) NOT NULL,
    contact VARCHAR(64) NOT NULL,
    phone VARCHAR(32) NOT NULL,
    road_text VARCHAR(500) NOT NULL,
    occupy_date DATE NOT NULL,
    start_time VARCHAR(5) NOT NULL,
    end_time VARCHAR(5) NOT NULL,
    reason VARCHAR(500) NOT NULL,
    status VARCHAR(16) NOT NULL,
    created_at DATETIME NOT NULL,
    reply_operator_id BIGINT NULL,
    reply_operator VARCHAR(64) NULL,
    reply_dept VARCHAR(128) NULL,
    reply_at DATETIME NULL,
    reply_opinion VARCHAR(500) NULL,
    PRIMARY KEY (id),
    CONSTRAINT fk_complaint_app FOREIGN KEY (application_id) REFERENCES occupy_application (id) ON DELETE CASCADE,
    CONSTRAINT fk_complaint_owner FOREIGN KEY (owner_id) REFERENCES sys_user (id)
);
CREATE INDEX idx_complaint_status ON complaint (status, created_at);
CREATE INDEX idx_complaint_owner ON complaint (owner_id, created_at);
CREATE INDEX idx_complaint_app ON complaint (application_id);

-- 11. 投诉照片 ---------------------------------------------------------------
CREATE TABLE complaint_photo (
    id BIGINT NOT NULL AUTO_INCREMENT,
    complaint_id BIGINT NOT NULL,
    photo_url VARCHAR(1000) NOT NULL,
    sort_no INT NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    CONSTRAINT fk_photo_complaint FOREIGN KEY (complaint_id) REFERENCES complaint (id) ON DELETE CASCADE
);
CREATE INDEX idx_photo_complaint ON complaint_photo (complaint_id, sort_no);

-- 12. 刷新令牌 ---------------------------------------------------------------
CREATE TABLE auth_refresh_token (
    id BIGINT NOT NULL AUTO_INCREMENT,
    user_id BIGINT NOT NULL,
    token_hash VARCHAR(64) NOT NULL,
    expires_at DATETIME NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME NOT NULL,
    PRIMARY KEY (id),
    CONSTRAINT fk_token_user FOREIGN KEY (user_id) REFERENCES sys_user (id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX uk_token_hash ON auth_refresh_token (token_hash);
CREATE INDEX idx_token_user ON auth_refresh_token (user_id, revoked);
