package com.pcxx.roadoccupy.domain.enums;

/** 单据来源：劳务端提交 / 管理员现场补录。 */
public enum OccupySource {
    LABOR("劳务提交"),
    MANAGER("管理员录入");

    private final String label;

    OccupySource(String label) {
        this.label = label;
    }

    public String getLabel() {
        return label;
    }
}
