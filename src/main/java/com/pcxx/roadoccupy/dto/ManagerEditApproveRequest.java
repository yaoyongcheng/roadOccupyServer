package com.pcxx.roadoccupy.dto;

import javax.validation.constraints.NotBlank;
import javax.validation.constraints.Size;

import lombok.Getter;
import lombok.Setter;

/** 管理员「修改后通过」请求：在表单基础上必须填写调整说明。 */
@Getter
@Setter
public class ManagerEditApproveRequest extends ApplicationSaveRequest {

    @NotBlank(message = "请填写调整说明，分包端会看到")
    @Size(max = 500, message = "调整说明不能超过 500 字")
    private String adjustNote;
}
