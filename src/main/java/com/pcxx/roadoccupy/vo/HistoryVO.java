package com.pcxx.roadoccupy.vo;

import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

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
public class HistoryVO {

    private LocalDateTime time;
    private String operator;
    private String action;

    @Builder.Default
    private List<HistoryChangeVO> changes = new ArrayList<>();
}
