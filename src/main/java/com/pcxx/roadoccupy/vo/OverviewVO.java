package com.pcxx.roadoccupy.vo;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 占道总图：按日期 + 时段返回道路着色、统计与占道明细。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class OverviewVO {

    private LocalDate date;
    private String startTime;
    private String endTime;
    private String periodLabel;
    private String periodText;

    private Summary summary;

    @Builder.Default
    private List<RoadStateVO> roads = new ArrayList<>();

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class Summary {
        private int total;
        private int full;
        private int half;
        private int conflict;
    }
}
