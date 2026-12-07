package com.pcxx.roadoccupy.vo;

import java.time.LocalDateTime;

import lombok.Builder;
import lombok.Getter;

/** 外部系统凭据状态（不含任何明文）。 */
@Getter
@Builder
public class CredentialVO {

    private String systemCode;

    private String systemName;

    private String baseUrl;

    /** 账号掩码，如 su****in。 */
    private String accountMasked;

    /** 是否已录入过凭据。 */
    private boolean configured;

    private boolean enabled;

    private Short keyVersion;

    private LocalDateTime updatedAt;

    private String updatedBy;
}
