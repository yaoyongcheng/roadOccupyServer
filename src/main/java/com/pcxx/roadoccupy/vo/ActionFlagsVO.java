package com.pcxx.roadoccupy.vo;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 前端按钮可用性，避免前端重复推断状态机。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ActionFlagsVO {

    private boolean canWithdraw;
    private boolean canResubmit;
    private boolean canContinue;
    private boolean canComplain;
    private boolean canApprove;
    private boolean canEdit;
}
