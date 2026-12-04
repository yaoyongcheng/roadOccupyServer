package com.pcxx.roadoccupy.domain.enums;

/** 现场投诉状态。 */
public enum ComplaintStatus {
    SUBMITTED("待回复"),
    REPLIED("已回复");

    private final String label;

    ComplaintStatus(String label) {
        this.label = label;
    }

    public String getLabel() {
        return label;
    }
}
