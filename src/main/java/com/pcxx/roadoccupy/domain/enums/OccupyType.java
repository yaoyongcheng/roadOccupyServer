package com.pcxx.roadoccupy.domain.enums;

/** 占道类型：全幅 / 半幅。 */
public enum OccupyType {
    FULL("全占"),
    HALF("半占");

    private final String label;

    OccupyType(String label) {
        this.label = label;
    }

    public String getLabel() {
        return label;
    }
}
