package com.pcxx.roadoccupy.support;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;

import com.pcxx.roadoccupy.domain.entity.Application;

import lombok.Getter;

/** 同一道路、同一天、时间重叠的一组申请（服务内部模型，转 VO 前使用）。 */
@Getter
public class ConflictGroup {

    private final LocalDate date;
    private final String featureId;
    private final ConflictSeverity severity;
    private final List<Application> applications;
    private final int maxOverlapMinutes;

    public ConflictGroup(LocalDate date, String featureId, ConflictSeverity severity,
            List<Application> applications, int maxOverlapMinutes) {
        this.date = date;
        this.featureId = featureId;
        this.severity = severity;
        this.applications = new ArrayList<>(applications);
        this.maxOverlapMinutes = maxOverlapMinutes;
    }

    public String getKey() {
        return date + "__" + featureId;
    }

    public String getOverlapText() {
        return maxOverlapMinutes > 0 ? "重叠 " + maxOverlapMinutes + " 分钟" : "";
    }
}
