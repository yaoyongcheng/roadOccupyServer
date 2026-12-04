package com.pcxx.roadoccupy.vo;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 管理端工作台顶部指标。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class WorkbenchSummaryVO {

    private long pendingCount;
    private long conflictCount;
    private long approvedToday;
    private long approvedTomorrow;
}
