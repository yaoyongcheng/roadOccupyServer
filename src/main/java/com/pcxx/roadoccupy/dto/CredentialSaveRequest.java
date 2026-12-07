package com.pcxx.roadoccupy.dto;

import javax.validation.constraints.NotBlank;
import javax.validation.constraints.Pattern;
import javax.validation.constraints.Size;

import lombok.Getter;
import lombok.Setter;

/** 外部系统凭据写入请求：明文只在这一次请求里出现，落库前立即加密。 */
@Getter
@Setter
public class CredentialSaveRequest {

    @NotBlank(message = "系统名称不能为空")
    @Size(max = 128, message = "系统名称不能超过 128 字")
    private String systemName;

    @NotBlank(message = "系统地址不能为空")
    @Size(max = 255, message = "系统地址不能超过 255 字")
    @Pattern(regexp = "^https?://.+", message = "系统地址必须以 http:// 或 https:// 开头")
    private String baseUrl;

    @NotBlank(message = "账号不能为空")
    @Size(max = 128, message = "账号不能超过 128 字")
    private String account;

    @NotBlank(message = "密码不能为空")
    @Size(max = 256, message = "密码不能超过 256 字")
    private String password;

    /** 是否启用；为空时沿用原值（新建默认启用）。 */
    private Boolean enabled;
}
