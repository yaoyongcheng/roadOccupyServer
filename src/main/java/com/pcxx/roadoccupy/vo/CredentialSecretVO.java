package com.pcxx.roadoccupy.vo;

import java.time.LocalDateTime;

import lombok.Builder;
import lombok.Getter;

/**
 * 解密后的凭据，仅用于服务端调用外部系统。
 * <p>
 * 只在明确请求（带 reveal=true）或服务端集成流程中产生，绝不进日志、不进缓存。
 */
@Getter
@Builder
public class CredentialSecretVO {

    private String systemCode;

    private String systemName;

    private String baseUrl;

    private String account;

    private String password;

    private LocalDateTime updatedAt;
}
