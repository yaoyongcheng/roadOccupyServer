package com.pcxx.roadoccupy.dto;

import java.util.ArrayList;
import java.util.List;

import javax.validation.constraints.NotEmpty;
import javax.validation.constraints.Size;

import lombok.Getter;
import lombok.Setter;

/** 协调会「通过原单并驳回后者」：按提交时间保留最早一张。 */
@Getter
@Setter
public class ResolveConflictRequest {

    @NotEmpty(message = "请选择需要处理的申请")
    @Size(max = 20, message = "一次最多处理 20 张申请")
    private List<Long> applicationIds = new ArrayList<>();
}
