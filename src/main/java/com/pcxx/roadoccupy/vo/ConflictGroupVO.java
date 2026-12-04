package com.pcxx.roadoccupy.vo;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 同一道路同一天的一组冲突（协调会 / 冲突对比页使用）。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ConflictGroupVO {

    private String key;
    private LocalDate date;
    private String featureId;
    private String roadName;
    private String severity;
    private String severityLabel;
    private String overlapText;

    @Builder.Default
    private List<ApplicationSummaryVO> applications = new ArrayList<>();
}
