package com.pcxx.roadoccupy.support;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.util.regex.Pattern;

/** 时间计算工具：完全对齐设计稿的时段语义（支持 24:00 作为当日结束）。 */
public final class TimeUtils {

    private static final Pattern HM = Pattern.compile("^([01]\\d|2[0-3]):[0-5]\\d$");
    private static final String END_OF_DAY = "24:00";

    private TimeUtils() {
    }

    public static boolean isValidTime(String hm) {
        return hm != null && HM.matcher(hm).matches();
    }

    public static boolean isValidEndTime(String hm) {
        return isValidTime(hm) || END_OF_DAY.equals(hm);
    }

    /** 转为当日分钟数，24:00 => 1440。 */
    public static int toMinutes(String hm) {
        if (hm == null) {
            return 0;
        }
        String value = hm.trim();
        if (END_OF_DAY.equals(value)) {
            return 24 * 60;
        }
        String[] parts = value.split(":");
        int hour = Integer.parseInt(parts[0]);
        int minute = parts.length > 1 ? Integer.parseInt(parts[1]) : 0;
        return hour * 60 + minute;
    }

    public static int durationMinutes(String start, String end) {
        return Math.max(0, toMinutes(end) - toMinutes(start));
    }

    /** 两个时段在同一天的重叠分钟数。 */
    public static int overlapMinutes(String startA, String endA, String startB, String endB) {
        int from = Math.max(toMinutes(startA), toMinutes(startB));
        int to = Math.min(toMinutes(endA), toMinutes(endB));
        return Math.max(0, to - from);
    }

    /** 占道实际结束时刻：24:00 视为次日 00:00。 */
    public static LocalDateTime endDateTime(LocalDate date, String endHm) {
        if (END_OF_DAY.equals(endHm)) {
            return date.plusDays(1).atStartOfDay();
        }
        return date.atTime(LocalTime.parse(endHm));
    }

    public static LocalDateTime startDateTime(LocalDate date, String startHm) {
        return date.atTime(LocalTime.parse(startHm));
    }

    public static String periodLabel(String start, String end) {
        return start + "–" + end;
    }
}
