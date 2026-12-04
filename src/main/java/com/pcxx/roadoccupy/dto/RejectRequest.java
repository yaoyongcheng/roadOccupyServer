package com.pcxx.roadoccupy.dto;

import javax.validation.constraints.NotBlank;
import javax.validation.constraints.Size;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class RejectRequest {

    @NotBlank(message = "驳回必须填写意见")
    @Size(max = 500, message = "驳回意见不能超过 500 字")
    private String opinion;
}
