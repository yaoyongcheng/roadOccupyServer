package com.pcxx.roadoccupy.support;

import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.domain.enums.OccupyType;

/** 展示文本工具，与设计稿 format.ts 输出保持一致。 */
public final class FormatUtils {

    private FormatUtils() {
    }

    /** 里程桩号：123 => K0+123。 */
    public static String chainage(int meters) {
        int safe = Math.max(0, meters);
        int km = safe / 1000;
        int rest = safe % 1000;
        return String.format("K%d+%03d", km, rest);
    }

    /** 路段文本：道路名 K0+000～K0+060 约 60m。 */
    public static String segmentText(Road road, int startM, int endM) {
        int length = Math.max(0, endM - startM);
        String name = road == null ? "未知道路" : road.getName();
        return String.format("%s %s～%s 约 %dm", name, chainage(startM), chainage(endM), length);
    }

    public static String occupyText(OccupyType type) {
        return type == null ? "未选" : type.getLabel();
    }

    /** 单位简称推断，与设计稿 guessShort 一致。 */
    public static String guessShort(String unit) {
        if (unit == null) {
            return "单位";
        }
        String[][] table = {
                {"中建三局钢构", "钢构"},
                {"中建三局安装", "安装"},
                {"中建三局", "三局"},
                {"浙江建工", "浙建"},
                {"上海宝冶", "宝冶"},
                {"江苏南通", "南通"},
                {"华西屋面", "华西"},
                {"广东电白", "电白"},
                {"安徽送变电", "送变电"},
                {"场保部", "场保"}
        };
        for (String[] row : table) {
            if (unit.contains(row[0])) {
                return row[1];
            }
        }
        String compact = unit.replaceAll("\\s", "");
        return compact.isEmpty() ? "单位" : compact.substring(0, Math.min(2, compact.length()));
    }
}
