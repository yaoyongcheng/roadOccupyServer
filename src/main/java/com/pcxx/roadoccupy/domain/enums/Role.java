package com.pcxx.roadoccupy.domain.enums;

/** 用户角色：劳务分包人员 / 项目管理人员（场保部）。 */
public enum Role {
    LABOR("劳务分包"),
    MANAGER("项目管理人员");

    private final String label;

    Role(String label) {
        this.label = label;
    }

    public String getLabel() {
        return label;
    }
}
