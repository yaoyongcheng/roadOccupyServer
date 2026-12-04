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
public class SegmentVO {

    private String featureId;
    private String roadName;
    private String area;
    private double roadLengthM;
    private String rangeMode;
    private int startM;
    private int endM;
    private String occupyType;
    private String occupyText;
    /** 例如「4#… K0+000～K0+060 约 60m」。 */
    private String chainageText;
}
