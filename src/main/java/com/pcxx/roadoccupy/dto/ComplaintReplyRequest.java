package com.pcxx.roadoccupy.dto;

import javax.validation.constraints.NotBlank;
import javax.validation.constraints.Size;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class ComplaintReplyRequest {

    @NotBlank(message = "请填写回复意见")
    @Size(max = 500, message = "回复意见不能超过 500 字")
    private String opinion;
}
