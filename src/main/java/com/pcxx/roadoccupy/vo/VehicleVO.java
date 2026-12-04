package com.pcxx.roadoccupy.vo;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class VehicleVO {

    private String type;
    private int count;
    private String note;
    /** 例如「汽车吊×1」，类型为其他时展示备注名称。 */
    private String displayText;
}
