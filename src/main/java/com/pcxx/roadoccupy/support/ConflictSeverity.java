package com.pcxx.roadoccupy.support;

/** 冲突严重程度：双方全幅为严重，其余为一般。 */
public enum ConflictSeverity {
    SEVERE("严重"),
    GENERAL("一般");

    private final String label;

    ConflictSeverity(String label) {
        this.label = label;
    }

    public String getLabel() {
        return label;
    }
}
