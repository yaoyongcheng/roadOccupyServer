package com.pcxx.roadoccupy.service;

import java.util.ArrayList;
import java.util.List;

/**
 * 厂区外围道路：源系统地图上画着、但不在 {@code polygons/polylines} 接口里的那几条市政路。
 * <p>
 * {@code 黄金园路}、{@code 黄金园路辅路}、{@code 龙家湖大桥}、{@code 武咸路} 在源系统里来自底图瓦片，
 * 接口只回场内绿道（48 条），所以这几条一直没进我们的矢量底图。这里按源系统地图截图做地理配准
 * （场内绿道网与源矢量包围盒拟合，误差约 1 个像素 ≈ 1 米）后把中心线固化下来，
 * 每次同步都由 {@link MapProjector} 重新画进底图，源系统重画截图也不影响。
 * <p>
 * 坐标是火星坐标（GCJ-02，源系统底图用的同一套），与源系统矢量的 lng/lat 同一基准，不需要转换。
 */
public final class MapContextRoads {

    /** 一条外围道路。 */
    public static final class Road {
        /** 名称，同时作为图上的标注文字。 */
        public final String name;
        /** 中心线，[lng, lat] 序列。 */
        public final double[][] points;
        /** 车行道宽度（米）。 */
        public final double widthM;
        /** 路面填充色。 */
        public final String fill;
        /** 边线色。 */
        public final String casing;
        /** 图上是否标路名。 */
        public final boolean label;
        /** 路名放在折线的哪个位置（0 起点、1 终点），两条平行路错开避免叠字。 */
        public final double labelAt;

        Road(String name, double[][] points, double widthM, String fill, String casing, boolean label,
                double labelAt) {
            this.name = name;
            this.points = points;
            this.widthM = widthM;
            this.fill = fill;
            this.casing = casing;
            this.label = label;
            this.labelAt = labelAt;
        }
    }

    /** 黄金园路中心线（自北向南，按源系统截图逐行取中点后抽稀）。 */
    private static final double[][] GOLDEN_GARDEN = {
            { 114.257641, 30.399346 },
            { 114.257719, 30.398916 },
            { 114.257829, 30.398487 },
            { 114.257886, 30.398057 },
            { 114.257970, 30.397627 },
            { 114.258054, 30.397197 },
            { 114.258137, 30.396768 },
            { 114.258216, 30.396338 },
            { 114.258268, 30.395908 },
            { 114.258320, 30.395479 },
            { 114.258362, 30.395049 },
            { 114.258388, 30.394619 },
            { 114.258441, 30.394028 },
            { 114.258498, 30.393599 },
            { 114.258566, 30.393169 },
            { 114.258639, 30.392739 },
            { 114.258723, 30.392309 },
            { 114.258843, 30.391665 },
            { 114.258995, 30.391128 },
            { 114.258968, 30.390537 },
            { 114.258968, 30.390107 },
            { 114.258953, 30.389678 },
            { 114.258932, 30.389248 },
    };

    /** 龙家湖大桥中心线（自东北向西南）。 */
    private static final double[][] LONGJIAHU_BRIDGE = {
            { 114.246187, 30.393599 },
            { 114.245999, 30.393169 },
            { 114.245738, 30.392739 },
            { 114.245456, 30.392309 },
            { 114.245210, 30.391880 },
            { 114.244964, 30.391450 },
            { 114.244718, 30.391020 },
            { 114.244488, 30.390591 },
            { 114.244258, 30.390161 },
            { 114.244039, 30.389731 },
            { 114.243830, 30.389302 },
            { 114.243804, 30.389248 },
    };

    /** 武咸路取黄金园路北段（过了厂区东北路口继续向北的那一截）。 */
    private static final double WUXIAN_SPLIT_LAT = 30.397627;

    /** 辅路相对主路的横向偏移（米）：主路半宽 + 辅路半宽 + 中间绿带。 */
    private static final double SERVICE_OFFSET_M = 26d;

    private static final List<Road> ROADS = build();

    private MapContextRoads() {
    }

    /** 全部外围道路（主路、两侧辅路、跨湖桥、北段主干道）。 */
    public static List<Road> all() {
        return ROADS;
    }

    private static List<Road> build() {
        List<Road> roads = new ArrayList<>();

        // 武咸路：黄金园路北段单独切出来，路口以南仍叫黄金园路
        List<double[]> north = new ArrayList<>();
        for (double[] pt : GOLDEN_GARDEN) {
            if (pt[1] >= WUXIAN_SPLIT_LAT) {
                north.add(pt);
            }
        }
        if (north.size() >= 2) {
            roads.add(new Road("武咸路", north.toArray(new double[0][]), 34d, "#FFF0BB", "#FFFFFF", true, 0.45d));
        }
        double[][] golden = GOLDEN_GARDEN;
        roads.add(new Road("黄金园路", golden, 34d, "#FFF0BB", "#FFFFFF", true, 0.72d));

        // 辅路：主路两侧各一条，沿法线平移
        roads.add(new Road("黄金园路辅路", offset(golden, -SERVICE_OFFSET_M), 8d, "#FFFFFF", "#C9D0D8", true, 0.3d));
        roads.add(new Road("黄金园路辅路", offset(golden, SERVICE_OFFSET_M), 8d, "#FFFFFF", "#C9D0D8", false, 0.5d));

        roads.add(new Road("龙家湖大桥", LONGJIAHU_BRIDGE, 30d, "#FFAC4D", "#E08A2B", true, 0.5d));
        return roads;
    }

    /**
     * 沿中心线法线平移一段距离（米，正数向东侧）。
     * 只在局部做米制换算，折线短、纬度变化小，误差可忽略。
     */
    private static double[][] offset(double[][] line, double meters) {
        double cosLat = Math.cos(Math.toRadians(line[line.length / 2][1]));
        double[][] out = new double[line.length][2];
        for (int i = 0; i < line.length; i += 1) {
            double[] prev = line[Math.max(0, i - 1)];
            double[] next = line[Math.min(line.length - 1, i + 1)];
            double dx = (next[0] - prev[0]) * METERS_PER_LNG * cosLat;
            double dy = (next[1] - prev[1]) * METERS_PER_LAT;
            double len = Math.hypot(dx, dy);
            if (len == 0) {
                out[i] = line[i].clone();
                continue;
            }
            // 法线 = (dy, -dx)/len；lng 方向再除回 cos 补偿
            double nx = dy / len;
            double ny = -dx / len;
            out[i][0] = line[i][0] + meters * nx / (METERS_PER_LNG * cosLat);
            out[i][1] = line[i][1] + meters * ny / METERS_PER_LAT;
        }
        return out;
    }

    private static final double METERS_PER_LAT = 110540d;
    private static final double METERS_PER_LNG = 111320d;
}
