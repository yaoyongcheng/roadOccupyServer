-- =============================================================================
-- 水平交通临时占道综合管理系统 V5：外部系统凭据
--
-- 用途：接入「武汉楚能二期项目」地图源系统（http://115.159.67.12:8080）时，
--       需要 super_admin 账号登录其开放接口。账号密码不得明文落库，
--       这里只存 AES-256-GCM 加密后的密文（含随机 IV），明文仅在服务端
--       按需解密、用完即弃，不写日志、不回传浏览器。
--
-- 密文格式：Base64(12 字节 IV || 密文 || 16 字节 GCM Tag)，带 "v1:" 前缀便于密钥轮换。
-- 密钥来自 app.integration.enc-key（环境变量 INTEGRATION_ENC_KEY 覆盖），绝不入库。
-- =============================================================================

CREATE TABLE external_credential (
    id BIGINT NOT NULL AUTO_INCREMENT,
    -- 系统标识，如 CHUNENG_MAP，同一系统只保留一条最新凭据
    system_code VARCHAR(64) NOT NULL,
    system_name VARCHAR(128) NOT NULL,
    base_url VARCHAR(255) NOT NULL,
    account_cipher VARCHAR(1024) NOT NULL,
    password_cipher VARCHAR(1024) NOT NULL,
    key_version SMALLINT NOT NULL DEFAULT 1,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    updated_by VARCHAR(64) NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uk_external_credential_code (system_code)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;
