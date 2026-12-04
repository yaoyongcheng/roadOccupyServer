package com.pcxx.roadoccupy.support;

import java.util.Arrays;
import java.util.Collections;
import java.util.List;

/** 与前端设计稿保持一致的枚举字典与校验规则。 */
public final class MetaData {

    public static final List<String> PURPOSES = Collections.unmodifiableList(Arrays.asList(
            "钢结构吊装", "混凝土浇筑", "构件卸车", "材料堆放", "其他"));

    public static final List<String> VEHICLE_TYPES = Collections.unmodifiableList(Arrays.asList(
            "汽车吊", "天泵", "随车吊", "地泵", "混凝土泵车", "其他"));

    public static final List<String> SAFETY_MEASURES = Collections.unmodifiableList(Arrays.asList(
            "交通警示标志", "警戒线", "指挥人员", "夜间红灯", "围栏栏杆", "路锥", "其他"));

    public static final List<String> REJECT_PRESETS = Collections.unmodifiableList(Arrays.asList(
            "时段不合适", "路段已被占用", "用途与总平面冲突", "资料不全"));

    private MetaData() {
    }

    public static boolean isValidPurpose(String purpose) {
        return PURPOSES.contains(purpose);
    }

    public static boolean isValidVehicleType(String type) {
        return VEHICLE_TYPES.contains(type);
    }

    public static boolean isValidMeasure(String measure) {
        return SAFETY_MEASURES.contains(measure);
    }
}
