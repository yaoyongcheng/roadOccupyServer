package com.pcxx.roadoccupy.vo;

import java.time.LocalDateTime;

import com.pcxx.roadoccupy.domain.enums.ApprovalAction;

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
public class ApprovalVO {

    private Long approverId;
    private String approver;
    private String dept;
    private LocalDateTime time;
    private String opinion;
    private ApprovalAction action;
    private String actionText;
    private String adjustNote;
}
