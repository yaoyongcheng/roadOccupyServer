package com.pcxx.roadoccupy.vo;

import java.util.ArrayList;
import java.util.List;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 占道总图中一条道路的着色与占道明细。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class RoadStateVO {

    private String featureId;
    private String name;
    private String area;
    /** full / half / conflict / free。 */
    private String tone;
    private String toneLabel;
    private double roadLengthM;

    @Builder.Default
    private List<RoadApplicationVO> applications = new ArrayList<>();
}
