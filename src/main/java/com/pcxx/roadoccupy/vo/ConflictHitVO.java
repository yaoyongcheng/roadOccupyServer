package com.pcxx.roadoccupy.vo;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 单条冲突命中（当前单据 vs 另一张单据）。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ConflictHitVO {

    private Long otherId;
    private String otherCode;
    private String featureId;
    private String roadName;
    /** SEVERE（双方全幅）/ GENERAL。 */
    private String severity;
    private String severityLabel;
    private int overlapMinutes;
    private String otherUnit;
    private String otherPurpose;
    private String otherTime;
    private String otherType;
    private String selfTime;
}
