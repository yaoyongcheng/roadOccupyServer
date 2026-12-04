package com.pcxx.roadoccupy.domain.enums;

/** 占道里程范围模式：整段 / 自定义。 */
public enum RangeMode {
    ALL("整段"),
    CUSTOM("自定义");

    private final String label;

    RangeMode(String label) {
        this.label = label;
    }

    public String getLabel() {
        return label;
    }
}
