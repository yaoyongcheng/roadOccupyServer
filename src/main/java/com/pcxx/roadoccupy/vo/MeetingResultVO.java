package com.pcxx.roadoccupy.vo;

import java.time.LocalDate;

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
public class MeetingResultVO {

    private LocalDate date;
    private int approvedCount;
    private int conflictCount;
    private String message;
}
