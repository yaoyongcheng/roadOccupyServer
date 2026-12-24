-- =============================================================================
-- V14 管理员桌面管理台
--
-- 为电脑端「管理员桌面管理台」补充持久化表：
--   sys_role / sys_permission / sys_role_permission   角色与权限配置（内置角色 + 权限目录 + 角色授权）
--   sys_user_permission                               账号授权（在角色权限之外对单个账号额外授权）
--   process_node                                      申请流程节点（内置节点对应现有审批状态机，支持扩展节点）
--   map_sync_record                                   地图更新记录（每次从源系统同步的成功 / 失败留痕）
--
-- 说明：
--   - 角色仍沿用 LABOR / AREA_MANAGER / MANAGER 三个内置角色，登录与审批逻辑不改；
--   - 权限目录用于管理台「权限管理」模块的配置与展示，角色授权默认值与现状保持一致；
--   - 既有 map_snapshot / map_snapshot_feature / map_snapshot_picture 表保持不变；
--   - 脚本幂等（CREATE TABLE IF NOT EXISTS / INSERT IGNORE），可重复执行。
-- =============================================================================

SET NAMES utf8mb4;

-- 1. 角色 ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS sys_role (
    code VARCHAR(32) NOT NULL,
    name VARCHAR(64) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    builtin BOOLEAN NOT NULL DEFAULT TRUE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    sort_no INT NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (code)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

INSERT IGNORE INTO sys_role (code, name, description, builtin, enabled, sort_no) VALUES
('LABOR', '劳务分包', '提交占道申请，查看本人单据、实时地图与占道总图。', TRUE, TRUE, 1),
('AREA_MANAGER', '片区经理', '负责所辖片区的第一级审批（待审批 → 预审批）。', TRUE, TRUE, 2),
('MANAGER', '场保部管理员', '负责第二级终审、平台配置与管理员桌面管理台。', TRUE, TRUE, 3);

-- 2. 权限目录 -----------------------------------------------------------------
CREATE TABLE IF NOT EXISTS sys_permission (
    code VARCHAR(64) NOT NULL,
    module_code VARCHAR(32) NOT NULL,
    module_name VARCHAR(64) NOT NULL,
    name VARCHAR(64) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    sort_no INT NOT NULL DEFAULT 0,
    PRIMARY KEY (code)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

INSERT IGNORE INTO sys_permission (code, module_code, module_name, name, description, sort_no) VALUES
('account.view',       'account',    '账号管理', '查看账号',       '查看账号列表与账号资料。', 1),
('account.manage',     'account',    '账号管理', '维护账号',       '新增、编辑、启用 / 停用、删除账号。', 2),
('permission.view',    'permission', '权限管理', '查看权限配置',   '查看角色与权限配置、账号授权情况。', 3),
('permission.manage',  'permission', '权限管理', '维护权限配置',   '调整角色权限、配置账号额外授权。', 4),
('map.view',           'map',        '地图管理', '查看地图版本',   '查看地图版本列表与地图更新状态。', 5),
('map.sync',           'map',        '地图管理', '更新地图数据',   '从源系统同步最新地图版本。', 6),
('map.live',           'map',        '地图管理', '查看实时地图',   '查看当前时刻正在占道的点位。', 7),
('map.overview',       'map',        '地图管理', '查看占道总图',   '查看指定日期的占道总图与审批汇总。', 8),
('flow.view',          'flow',       '流程节点', '查看流程节点',   '查看申请流程节点配置与顺序。', 9),
('flow.manage',        'flow',       '流程节点', '维护流程节点',   '新增、编辑、启停、排序、删除扩展流程节点。', 10),
('application.view',   'business',   '审批业务', '查看占道申请',   '查看占道申请列表与详情。', 11),
('application.create', 'business',   '审批业务', '提交占道申请',   '新建、修改并提交占道申请。', 12),
('application.approve','business',   '审批业务', '审批占道申请',   '通过或驳回占道申请、批量终审。', 13),
('complaint.handle',   'business',   '审批业务', '处理现场投诉',   '回复现场投诉并留痕。', 14);

-- 3. 角色权限 -----------------------------------------------------------------
CREATE TABLE IF NOT EXISTS sys_role_permission (
    role_code VARCHAR(32) NOT NULL,
    permission_code VARCHAR(64) NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (role_code, permission_code),
    CONSTRAINT fk_role_permission_role FOREIGN KEY (role_code) REFERENCES sys_role (code) ON DELETE CASCADE,
    CONSTRAINT fk_role_permission_permission FOREIGN KEY (permission_code) REFERENCES sys_permission (code) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

-- 劳务分包：本人申请 + 实时地图
INSERT IGNORE INTO sys_role_permission (role_code, permission_code) VALUES
('LABOR', 'application.view'),
('LABOR', 'application.create'),
('LABOR', 'map.live');

-- 片区经理：第一级审批 + 查看地图
INSERT IGNORE INTO sys_role_permission (role_code, permission_code) VALUES
('AREA_MANAGER', 'application.view'),
('AREA_MANAGER', 'application.approve'),
('AREA_MANAGER', 'map.live'),
('AREA_MANAGER', 'map.overview');

-- 场保部管理员：默认拥有全部权限（与现有管理端能力范围一致）
INSERT IGNORE INTO sys_role_permission (role_code, permission_code)
SELECT 'MANAGER', code FROM sys_permission;

-- 4. 账号授权（角色之外的额外权限） --------------------------------------------
CREATE TABLE IF NOT EXISTS sys_user_permission (
    user_id BIGINT NOT NULL,
    permission_code VARCHAR(64) NOT NULL,
    granted_by VARCHAR(64) NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, permission_code),
    CONSTRAINT fk_user_permission_user FOREIGN KEY (user_id) REFERENCES sys_user (id) ON DELETE CASCADE,
    CONSTRAINT fk_user_permission_permission FOREIGN KEY (permission_code) REFERENCES sys_permission (code) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

-- 5. 申请流程节点 --------------------------------------------------------------
CREATE TABLE IF NOT EXISTS process_node (
    id BIGINT NOT NULL AUTO_INCREMENT,
    node_key VARCHAR(64) NOT NULL,
    name VARCHAR(64) NOT NULL,
    -- SUBMIT=提交节点 / APPROVAL=审批节点 / NOTIFY=知会节点
    node_type VARCHAR(16) NOT NULL DEFAULT 'APPROVAL',
    role_code VARCHAR(32) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    builtin BOOLEAN NOT NULL DEFAULT FALSE,
    sort_no INT NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uk_process_node_key (node_key),
    KEY idx_process_node_sort (sort_no, id),
    CONSTRAINT fk_process_node_role FOREIGN KEY (role_code) REFERENCES sys_role (code)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

-- 内置节点与现有两级审批状态机一一对应：
--   SUBMIT（DRAFT → PENDING）→ AREA_APPROVAL（PENDING → SITE_PENDING）→ SITE_APPROVAL（SITE_PENDING → APPROVED）
INSERT IGNORE INTO process_node (node_key, name, node_type, role_code, description, enabled, builtin, sort_no) VALUES
('SUBMIT', '提交申请', 'SUBMIT', 'LABOR', '劳务分包填写占道信息并提交，单据由草稿转为待审批。', TRUE, TRUE, 1),
('AREA_APPROVAL', '片区经理审批', 'APPROVAL', 'AREA_MANAGER', '片区经理对管辖范围内的占道申请进行第一级审批，通过后转场保部终审。', TRUE, TRUE, 2),
('SITE_APPROVAL', '场保部审批', 'APPROVAL', 'MANAGER', '场保部进行第二级终审，通过后占道申请正式生效。', TRUE, TRUE, 3);

-- 6. 地图更新记录 --------------------------------------------------------------
CREATE TABLE IF NOT EXISTS map_sync_record (
    id BIGINT NOT NULL AUTO_INCREMENT,
    system_code VARCHAR(64) NOT NULL,
    -- SUCCESS / FAILED
    status VARCHAR(16) NOT NULL,
    version_id BIGINT NULL,
    version_name VARCHAR(64) NULL,
    snapshot_id BIGINT NULL,
    operator_id BIGINT NULL,
    operator_name VARCHAR(64) NOT NULL DEFAULT '',
    message VARCHAR(500) NOT NULL DEFAULT '',
    duration_ms INT NOT NULL DEFAULT 0,
    started_at DATETIME NOT NULL,
    finished_at DATETIME NULL,
    PRIMARY KEY (id),
    KEY idx_map_sync_started (started_at, id)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;
