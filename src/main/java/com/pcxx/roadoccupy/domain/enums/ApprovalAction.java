package com.pcxx.roadoccupy.domain.enums;

/** 审批动作。 */
public enum ApprovalAction {
    APPROVE("通过"),
    REJECT("驳回"),
    APPROVE_AFTER_EDIT("修改后通过"),
    CANCEL("取消占道");

    private final String label;

    ApprovalAction(String label) {
        this.label = label;
    }

    public String getLabel() {
        return label;
    }
}
