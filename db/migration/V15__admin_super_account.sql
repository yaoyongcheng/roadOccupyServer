-- 管理台专属超级管理员账号（独立管理台登录页使用，仅允许从管理台端登录）
-- 账号：super_manage / 初始密码：zd!2345（BCrypt 哈希，可在管理台账号管理内重置密码）
-- 幂等：已存在同名账号时不覆盖（保留已修改的密码与资料）
INSERT IGNORE INTO sys_user
    (account, password_hash, name, unit, unit_short, phone, title, role, enabled, created_at, updated_at)
VALUES
    ('super_manage', '$2a$10$CRoYIZ1zSOGcDZU8Os47zODSP8y/PVOydtbxCOn9WcJDEs6vj2ASS',
     '超级管理员', '系统管理', '系统管理', '00000000000', '超级管理员', 'SUPER_ADMIN', TRUE, NOW(), NOW());
