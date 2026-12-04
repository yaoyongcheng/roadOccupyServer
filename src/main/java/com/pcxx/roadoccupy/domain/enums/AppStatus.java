package com.pcxx.roadoccupy.domain.enums;

/**
 * 申请单状态机：
 * DRAFT -> PENDING -> APPROVED -> EXPIRED
 * PENDING -> DRAFT（撤回）、PENDING -> REJECTED（驳回）
 * REJECTED -> PENDING（修改后重提）
 * APPROVED -> REJECTED（管理员取消占道，审批动作记 CANCEL）
 */
public enum AppStatus {
    DRAFT("草稿"),
    PENDING("待审批"),
    APPROVED("已通过"),
    REJECTED("已驳回"),
    EXPIRED("已完成");

    private final String label;

    AppStatus(String label) {
        this.label = label;
    }

    public String getLabel() {
        return label;
    }

    public boolean isOpen() {
        return this == PENDING || this == APPROVED;
    }
}
