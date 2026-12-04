package com.pcxx.roadoccupy.dto;

import javax.validation.constraints.Min;
import javax.validation.constraints.NotBlank;
import javax.validation.constraints.NotNull;

import lombok.Getter;
import lombok.Setter;

/** 占道路段。rangeMode=ALL 时 startM=0、endM=道路全长。 */
@Getter
@Setter
public class SegmentRequest {

    @NotBlank(message = "请选择占道道路")
    private String featureId;

    /** ALL / CUSTOM，缺省按 CUSTOM 处理。 */
    private String rangeMode;

    @NotNull(message = "请填写起始里程")
    @Min(value = 0, message = "起始里程不能为负")
    private Integer startM;

    @NotNull(message = "请填写结束里程")
    @Min(value = 0, message = "结束里程不能为负")
    private Integer endM;

    @NotBlank(message = "请选择占道类型")
    private String occupyType;
}
