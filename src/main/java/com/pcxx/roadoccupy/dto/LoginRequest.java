package com.pcxx.roadoccupy.dto;

import javax.validation.constraints.NotBlank;
import javax.validation.constraints.Size;

import com.pcxx.roadoccupy.domain.enums.Role;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class LoginRequest {

    @NotBlank(message = "请输入账号")
    @Size(max = 64, message = "账号长度不能超过 64")
    private String account;

    @NotBlank(message = "请输入密码")
    @Size(max = 64, message = "密码长度不能超过 64")
    private String password;

    /** 可选：登录页选择的角色，传入时需与账号角色一致。 */
    private Role role;
}
