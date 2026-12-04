package com.pcxx.roadoccupy.dto;

import javax.validation.constraints.Min;
import javax.validation.constraints.Size;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class VehicleRequest {

    /** 汽车吊 / 天泵 / 随车吊 / 地泵 / 混凝土泵车 / 其他；为空的行会被忽略。 */
    private String type;

    @Min(value = 1, message = "车辆数量至少为 1")
    private int count = 1;

    /** 类型为「其他」时的名称，例如运输车、电缆盘。 */
    @Size(max = 64, message = "车辆名称不能超过 64 字")
    private String note;
}
