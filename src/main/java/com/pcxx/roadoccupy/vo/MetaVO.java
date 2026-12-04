package com.pcxx.roadoccupy.vo;

import java.util.ArrayList;
import java.util.List;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 前端下拉选项与规则常量。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class MetaVO {

    @Builder.Default
    private List<String> purposes = new ArrayList<>();
    @Builder.Default
    private List<String> vehicleTypes = new ArrayList<>();
    @Builder.Default
    private List<String> safetyMeasures = new ArrayList<>();
    @Builder.Default
    private List<String> rejectPresets = new ArrayList<>();
    @Builder.Default
    private List<EnumOption> occupyTypes = new ArrayList<>();
    @Builder.Default
    private List<EnumOption> statuses = new ArrayList<>();
    @Builder.Default
    private List<EnumOption> complaintStatuses = new ArrayList<>();

    private int maxSegments;
    private int maxSubmitSegments;
    private int minSegmentMeters;
    private int maxPhotos;
    private int conflictOverlapMinutes;
    private String deadline;

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class EnumOption {
        private String value;
        private String label;
    }
}
