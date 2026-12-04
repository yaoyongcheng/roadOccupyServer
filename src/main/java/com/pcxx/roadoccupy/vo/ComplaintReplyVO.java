package com.pcxx.roadoccupy.vo;

import java.time.LocalDateTime;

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
public class ComplaintReplyVO {

    private String operator;
    private String dept;
    private LocalDateTime time;
    private String opinion;
}
