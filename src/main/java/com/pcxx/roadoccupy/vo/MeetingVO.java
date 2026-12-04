package com.pcxx.roadoccupy.vo;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 次日协调会视图：待审批数量 + 冲突分组。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class MeetingVO {

    private LocalDate date;
    private String meetingWindow;
    private long pendingCount;
    private int conflictCount;

    @Builder.Default
    private List<ConflictGroupVO> groups = new ArrayList<>();
}
