package com.pcxx.roadoccupy.dto;

import javax.validation.constraints.NotBlank;
import javax.validation.constraints.Pattern;
import javax.validation.constraints.Size;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class ProfileUpdateRequest {

    @NotBlank(message = "请填写姓名")
    @Size(max = 64, message = "姓名不能超过 64 字")
    private String name;

    @NotBlank(message = "请填写所属单位")
    @Size(max = 128, message = "单位不能超过 128 字")
    private String unit;

    @NotBlank(message = "请填写联系电话")
    @Pattern(regexp = "^[0-9+\\-]{6,20}$", message = "联系电话格式不正确")
    private String phone;
}
