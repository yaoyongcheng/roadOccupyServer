package com.pcxx.roadoccupy.domain.entity;

import java.time.LocalDateTime;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.GeneratedValue;
import javax.persistence.GenerationType;
import javax.persistence.Id;
import javax.persistence.Table;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 外部系统访问凭据（账号密码只存 AES-GCM 密文）。 */
@Entity
@Table(name = "external_credential")
@Getter
@Setter
@NoArgsConstructor
public class ExternalCredential {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    /** 系统标识，例如 CHUNENG_MAP。 */
    @Column(name = "system_code", length = 64, nullable = false, unique = true)
    private String systemCode;

    @Column(name = "system_name", length = 128, nullable = false)
    private String systemName;

    @Column(name = "base_url", length = 255, nullable = false)
    private String baseUrl;

    /** Base64(IV || 密文 || Tag)，带 v1: 前缀。 */
    @Column(name = "account_cipher", length = 1024, nullable = false)
    private String accountCipher;

    @Column(name = "password_cipher", length = 1024, nullable = false)
    private String passwordCipher;

    @Column(name = "key_version", nullable = false)
    private Short keyVersion = 1;

    @Column(name = "enabled", nullable = false)
    private boolean enabled = true;

    @Column(name = "created_at", nullable = false)
    private LocalDateTime createdAt;

    @Column(name = "updated_at", nullable = false)
    private LocalDateTime updatedAt;

    @Column(name = "updated_by", length = 64)
    private String updatedBy;
}
