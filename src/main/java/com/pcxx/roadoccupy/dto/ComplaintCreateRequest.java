package com.pcxx.roadoccupy.dto;

import java.util.ArrayList;
import java.util.List;

import javax.validation.constraints.NotBlank;
import javax.validation.constraints.Size;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class ComplaintCreateRequest {

    @NotBlank(message = "请填写投诉原因")
    @Size(max = 500, message = "投诉原因不能超过 500 字")
    private String reason;

    /** 现场照片地址或 data URL，最多 3 张。 */
    @Size(max = 3, message = "最多 3 张照片")
    private List<String> photos = new ArrayList<>();
}
