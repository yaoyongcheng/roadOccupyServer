package com.pcxx.roadoccupy.dto;

import javax.validation.constraints.Size;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class ApprovalRequest {

    @Size(max = 500, message = "审批意见不能超过 500 字")
    private String opinion;
}
