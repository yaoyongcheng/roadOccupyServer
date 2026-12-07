package com.pcxx.roadoccupy.service;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import com.fasterxml.jackson.databind.JsonNode;
import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.support.JsonCodec;
import com.pcxx.roadoccupy.vo.MapSiteVO;

/**
 * 源系统地图投影器：把 GCJ-02 经纬度的地块 / 路线 / 点位投影成 400 宽的平面视口。
 * <p>
 * 实时接口（{@link SourceMapService}）与数据库快照同步（{@link MapSnapshotService}）
 * 都走这里，保证两条路径算出来的底图与要素完全一致。
 */
public final class MapProjector {

    /** 视口宽度固定 400，高度按厂区真实宽高比换算。 */
    public static final double VIEW_W = 400d;
    /**
     * 取景宽高比：把厂区连同外围的黄金园路、龙家湖大桥一起框进来，
     * 内容本身接近 1.3，按这个比例取景不裁道路、也不留大片空白。
     */
    private static final double VIEW_ASPECT = 1.3d;
    /** 取景四周留白（占厂区外接矩形的比例），把厂区外的一圈道路也带进画面。 */
    private static final double VIEW_PAD = 0.03d;
    /**
     * 底图整体逆时针旋转角（度，屏幕坐标）。
     * <p>厂区地块在源系统里是斜着的（路网一族约 26°、另一族约 64°），正北朝上时
     * 画面里的路全是斜的。转 26° 后路网变成横平竖直，
     * 「5#电解液储存库南路」这类南北向路段在图上就是竖直的，与容器边框平行。
     */
    private static final double ROTATE_DEG = 26d;
    /** 建筑名字号（视口单位）：源系统是青蓝色小字，手机端要再放大一档才看得清。 */
    private static final double LABEL_SIZE = 7.6d;
    /** 1 度纬度约 110540 米；经度按 cos(纬度) 收缩。 */
    private static final double METERS_PER_LAT = 110540d;
    private static final double METERS_PER_LNG = 111320d;
    /** 路名点位与路线的关联距离上限（度），约 65 米。 */
    private static final double LABEL_MATCH_DEGREE = 0.0006d;
    /** 小于该长度（米）的碎线不当作道路，避免出现十几个点的小短线。 */
    private static final double MIN_ROAD_METERS = 8d;

    private MapProjector() {
    }

    /** 投影结果：底图 SVG + 道路要素 + 完整原始要素。 */
    public static class Projection {
        public int viewW;
        public int viewH;
        public String svg;
        public List<Road> roads = new ArrayList<>();
        public List<Parcel> parcels = new ArrayList<>();
        public List<SourcePoint> points = new ArrayList<>();
        public int polygonCount;
        public int lineCount;
        public int pointCount;
    }

    /** 地块（面）。projected 为视口坐标，source 为原始 "lng,lat;..." 串。 */
    public static class Parcel {
        public long sourceId;
        public String name;
        public String source;
        public List<double[]> projected;
        public int zIndex;
        /** 源系统配色，底图按它渲染，尽量贴近源系统观感。 */
        public String fill = "#F4F6F8";
        public String frame = "#D9DEE6";
        public double frameWidth = 0.9d;
    }

    /** 源系统点位：type=0 是路名标注，其余为业务点位。 */
    public static class SourcePoint {
        public long sourceId;
        public String name;
        public int type;
        public double lng;
        public double lat;
        /** 投影到视口后的坐标。 */
        public double px;
        public double py;
    }

    private static class LineShape {
        final long id;
        final int width;
        final String color;
        final List<double[]> pts;

        LineShape(long id, int width, String color, List<double[]> pts) {
            this.id = id;
            this.width = width;
            this.color = color;
            this.pts = pts;
        }
    }

    private static class Label {
        final String name;
        final double lng;
        final double lat;

        Label(String name, double lng, double lat) {
            this.name = name;
            this.lng = lng;
            this.lat = lat;
        }
    }

    private static class Projector {
        final double centerLng;
        final double centerLat;
        final double cosLat;
        /** 逆时针旋转角（屏幕坐标，y 向下）的余弦 / 正弦。 */
        final double cosRot;
        final double sinRot;
        /** 每米多少视口单位。 */
        final double scale;
        /** 旋转后米制坐标系里，视口左上角对应的 (u, v)。 */
        final double minU;
        final double minV;

        Projector(double centerLng, double centerLat, double cosLat, double cosRot, double sinRot,
                double scale, double minU, double minV) {
            this.centerLng = centerLng;
            this.centerLat = centerLat;
            this.cosLat = cosLat;
            this.cosRot = cosRot;
            this.sinRot = sinRot;
            this.scale = scale;
            this.minU = minU;
            this.minV = minV;
        }

        /** 经纬度 → 视口坐标 {x, y}；换算成米后绕厂区中心逆时针转过 ROTATE_DEG。 */
        double[] view(double lng, double lat) {
            double[] uv = metersOf(lng, lat, centerLng, centerLat, cosLat, cosRot, sinRot);
            return new double[] { (uv[0] - minU) * scale, (uv[1] - minV) * scale };
        }
    }

    /**
     * 经纬度 → 以厂区中心为原点的米制坐标 {u, v}（v 向下）。
     * <p>旋转矩阵是屏幕坐标系下的逆时针：u' = u·cos + v·sin，v' = -u·sin + v·cos。
     * 这样厂区里东西向的那一族道路会转成水平、南北向那族转成竖直，画面「正向」，
     * 「5#电解液储存库南路」这类南北向路段在图上就是竖直的。
     */
    private static double[] metersOf(double lng, double lat, double centerLng, double centerLat,
            double cosLat, double cosRot, double sinRot) {
        double u = (lng - centerLng) * cosLat * METERS_PER_LNG;
        double v = (centerLat - lat) * METERS_PER_LAT;
        return new double[] { u * cosRot + v * sinRot, -u * sinRot + v * cosRot };
    }

    public static Projection project(SourceMapClient.RawMap raw, JsonCodec codec) {
        // ---------------- 解析几何 ----------------
        List<Parcel> polygons = new ArrayList<>();
        for (JsonNode node : raw.polygons) {
            String source = node.path("pg_position").asText("");
            List<double[]> pts = parse(source);
            if (pts.size() < 3) {
                continue;
            }
            Parcel parcel = new Parcel();
            parcel.sourceId = node.path("id").asLong();
            parcel.name = node.path("polygon_name").asText("");
            parcel.source = source;
            parcel.zIndex = node.path("z_index").asInt(0);
            parcel.projected = pts;
            // 直接沿用源系统的填充 / 边框配色，底图观感与源系统一致；
            // 纯白填充在编辑器里是「没设填充」，按透明处理，否则大区块会盖住整个厂区
            String rawFill = hexOr(node.path("pg_color").asText(""), "");
            parcel.fill = rawFill.isEmpty() || "#FFFFFF".equals(rawFill) ? "none" : rawFill;
            parcel.frame = borderOf(parcel.fill, node.path("pg_frame_color").asText(""));
            parcel.frameWidth = Math.max(0.7d, node.path("pg_frame_width").asDouble(1d) * 0.55d);
            polygons.add(parcel);
        }

        List<LineShape> lines = new ArrayList<>();
        List<String> lineSources = new ArrayList<>();
        for (JsonNode node : raw.polylines) {
            String source = node.path("line_position").asText("");
            List<double[]> pts = parse(source);
            if (pts.size() < 2) {
                continue;
            }
            lines.add(new LineShape(node.path("id").asLong(), node.path("line_width").asInt(3),
                    hexOr(node.path("line_color").asText(""), "#9AE59D"), pts));
            lineSources.add(source);
        }

        List<Label> labels = new ArrayList<>();
        List<SourcePoint> points = new ArrayList<>();
        for (JsonNode node : raw.points) {
            double lng = node.path("longitude").asDouble(Double.NaN);
            double lat = node.path("latitude").asDouble(Double.NaN);
            if (Double.isNaN(lng) || Double.isNaN(lat)) {
                continue;
            }
            SourcePoint point = new SourcePoint();
            point.sourceId = node.path("id").asLong();
            point.name = node.path("point_name").asText("").replaceAll("\\s+", "");
            point.type = node.path("point_type").asInt(-1);
            point.lng = lng;
            point.lat = lat;
            points.add(point);
            if (point.type == 0) {
                labels.add(new Label(point.name, lng, lat));
            }
        }

        // ---------------- 取景 ----------------
        // 只拿「厂区主体」定取景：区块* 是厂区外的大范围用地（大的有 10 公里见方），
        // 拿它取景会把厂房压成一小团；厂外道路同理，让它们自然被裁在画面外。
        List<double[]> framePts = new ArrayList<>();
        for (Parcel parcel : polygons) {
            if (parcel.name.startsWith("区块")) {
                continue;
            }
            framePts.addAll(parcel.projected);
        }
        if (framePts.isEmpty()) {
            for (Parcel parcel : polygons) {
                framePts.addAll(parcel.projected);
            }
        }
        if (framePts.isEmpty()) {
            for (LineShape line : lines) {
                framePts.addAll(line.pts);
            }
        }
        if (framePts.isEmpty()) {
            throw new IllegalStateException("源系统地图没有有效坐标");
        }
        // 取景以厂区主体为准：旋转后若把外围道路也算进外接矩形，
        // 厂区会被压到画面的中央一半（转 26° 后它们的包围盒撑得很大）。
        // 外围道路照常绘制，只是允许被容器边缘裁掉一部分，仍能看到它们进出画面。

        double minLng = Double.MAX_VALUE, maxLng = -Double.MAX_VALUE;
        double minLat = Double.MAX_VALUE, maxLat = -Double.MAX_VALUE;
        for (double[] pt : framePts) {
            minLng = Math.min(minLng, pt[0]);
            maxLng = Math.max(maxLng, pt[0]);
            minLat = Math.min(minLat, pt[1]);
            maxLat = Math.max(maxLat, pt[1]);
        }
        double cosLat = Math.cos(Math.toRadians((minLat + maxLat) / 2));
        double centerLng = (minLng + maxLng) / 2;
        double centerLat = (minLat + maxLat) / 2;

        // 先换米制、再逆时针转过 ROTATE_DEG，取景按旋转后的外接矩形算，
        // 这样旋转不会把厂区角落裁掉，画面依旧铺满容器。
        double cos = Math.cos(Math.toRadians(ROTATE_DEG));
        double sin = Math.sin(Math.toRadians(ROTATE_DEG));
        double minU = Double.MAX_VALUE, maxU = -Double.MAX_VALUE;
        double minV = Double.MAX_VALUE, maxV = -Double.MAX_VALUE;
        for (double[] pt : framePts) {
            double[] uv = metersOf(pt[0], pt[1], centerLng, centerLat, cosLat, cos, sin);
            minU = Math.min(minU, uv[0]);
            maxU = Math.max(maxU, uv[0]);
            minV = Math.min(minV, uv[1]);
            maxV = Math.max(maxV, uv[1]);
        }
        // 加留白，再按容器宽高比补齐（只扩不裁），渲染时容器里不会留空边
        double widthM = (maxU - minU) * (1 + VIEW_PAD * 2);
        double heightM = (maxV - minV) * (1 + VIEW_PAD * 2);
        if (widthM / heightM < VIEW_ASPECT) {
            widthM = heightM * VIEW_ASPECT;
        } else {
            heightM = widthM / VIEW_ASPECT;
        }
        double scale = VIEW_W / widthM;
        int viewH = (int) Math.round(VIEW_W / VIEW_ASPECT);
        double centerU = (minU + maxU) / 2;
        double centerV = (minV + maxV) / 2;
        Projector projector = new Projector(centerLng, centerLat, cosLat, cos, sin, scale,
                centerU - widthM / 2, centerV - heightM / 2);

        // 地块转视口坐标
        for (Parcel parcel : polygons) {
            parcel.projected = projectPoints(parcel.projected, projector);
        }
        // 点位转视口坐标
        for (SourcePoint point : points) {
            double[] view = projector.view(point.lng, point.lat);
            point.px = round(view[0]);
            point.py = round(view[1]);
        }

        // ---------------- 路名点位 → 最近路线 ----------------
        Map<Long, Label> lineNames = new LinkedHashMap<>();
        Map<Long, Double> lineNameDist = new LinkedHashMap<>();
        for (Label label : labels) {
            LineShape nearest = null;
            double nearestDist = Double.MAX_VALUE;
            for (LineShape line : lines) {
                double dist = distanceToLine(label.lng, label.lat, line.pts, cosLat);
                if (dist < nearestDist) {
                    nearestDist = dist;
                    nearest = line;
                }
            }
            if (nearest != null && nearestDist <= LABEL_MATCH_DEGREE) {
                Double exist = lineNameDist.get(nearest.id);
                if (exist == null || nearestDist < exist) {
                    lineNameDist.put(nearest.id, nearestDist);
                    lineNames.put(nearest.id, label);
                }
            }
        }

        // ---------------- 道路要素 ----------------
        Projection result = new Projection();
        result.viewW = (int) VIEW_W;
        result.viewH = viewH;
        result.polygonCount = polygons.size();
        result.lineCount = lines.size();
        result.pointCount = points.size();
        result.parcels = polygons;
        result.points = points;

        int sort = 1;
        for (int index = 0; index < lines.size(); index += 1) {
            LineShape line = lines.get(index);
            double length = lineLength(line.pts);
            if (length < MIN_ROAD_METERS) {
                continue;
            }
            List<double[]> projected = projectPoints(line.pts, projector);
            Label label = lineNames.get(line.id);
            String name = label == null ? "场内道路 " + line.id : label.name;
            double cx = projected.stream().mapToDouble(p -> p[0]).average().orElse(0);
            double cy = projected.stream().mapToDouble(p -> p[1]).average().orElse(0);

            Road road = new Road();
            road.setFeatureId("L" + line.id);
            road.setName(name);
            road.setArea(areaOf(cx, cy, viewH));
            road.setRoadType("ROAD");
            road.setPointsJson(pointsJson(projected));
            road.setLengthM(BigDecimal.valueOf(Math.round(length)).setScale(1, RoundingMode.HALF_UP));
            road.setWidthM(BigDecimal.valueOf(line.width >= 9 ? 8 : 4).setScale(1, RoundingMode.HALF_UP));
            road.setAllowHalf(line.width >= 9);
            road.setSortNo(sort++);
            road.setSourceGeometry(lineSources.get(index));
            result.roads.add(road);
        }

        result.svg = buildSvg(polygons, lines, projector, (int) VIEW_W, viewH);
        return result;
    }

    /** 要素转 MapSiteVO（只有道路会进前端地图接口，地块与点位随底图 SVG 呈现）。 */
    public static List<MapSiteVO.Feature> features(List<Road> roads, JsonCodec codec) {
        List<MapSiteVO.Feature> features = new ArrayList<>();
        for (Road road : roads) {
            features.add(MapSiteVO.Feature.builder()
                    .id(road.getFeatureId())
                    .type(road.getRoadType())
                    .name(road.getName())
                    .area(road.getArea())
                    .geometry(MapSiteVO.Geometry.builder()
                            .kind("polyline")
                            .points(codec.readRaw(road.getPointsJson()))
                            .lengthM(road.getLengthM() == null ? 0 : road.getLengthM().doubleValue())
                            .build())
                    .props(MapSiteVO.Props.builder()
                            .width(road.getWidthM() == null ? 0 : road.getWidthM().doubleValue())
                            .allowHalf(road.isAllowHalf())
                            .build())
                    .build());
        }
        return features;
    }

    /* ------------------------------- 几何计算 ------------------------------- */

    public static List<double[]> parse(String raw) {
        List<double[]> out = new ArrayList<>();
        if (raw == null || raw.trim().isEmpty()) {
            return out;
        }
        for (String pair : raw.split("[;\n]")) {
            String[] parts = pair.split("[,\\s]+");
            if (parts.length < 2) {
                continue;
            }
            try {
                double lng = Double.parseDouble(parts[0].trim());
                double lat = Double.parseDouble(parts[1].trim());
                out.add(new double[] {lng, lat});
            } catch (NumberFormatException ignored) {
                // 跳过脏点
            }
        }
        return out;
    }

    private static List<double[]> projectPoints(List<double[]> pts, Projector projector) {
        List<double[]> out = new ArrayList<>(pts.size());
        for (double[] pt : pts) {
            double[] view = projector.view(pt[0], pt[1]);
            out.add(new double[] { round(view[0]), round(view[1]) });
        }
        return out;
    }

    private static double lineLength(List<double[]> pts) {
        double sum = 0;
        for (int i = 1; i < pts.size(); i += 1) {
            double[] a = pts.get(i - 1);
            double[] b = pts.get(i);
            double dx = (b[0] - a[0]) * METERS_PER_LNG * Math.cos(Math.toRadians((a[1] + b[1]) / 2));
            double dy = (b[1] - a[1]) * METERS_PER_LAT;
            sum += Math.hypot(dx, dy);
        }
        return sum;
    }

    private static double distanceToLine(double lng, double lat, List<double[]> pts, double cosLat) {
        double best = Double.MAX_VALUE;
        for (int i = 1; i < pts.size(); i += 1) {
            double x1 = pts.get(i - 1)[0], y1 = pts.get(i - 1)[1];
            double x2 = pts.get(i)[0], y2 = pts.get(i)[1];
            double dx = (x2 - x1) * cosLat, dy = y2 - y1;
            double len2 = dx * dx + dy * dy;
            if (len2 == 0) {
                continue;
            }
            double ax = (lng - x1) * cosLat, ay = lat - y1;
            double t = Math.max(0, Math.min(1, (ax * dx + ay * dy) / len2));
            best = Math.min(best, Math.hypot(ax - t * dx, ay - t * dy));
        }
        return best;
    }

    private static String areaOf(double cx, double cy, int viewH) {
        if (cy < viewH * 0.34) {
            return "北侧";
        }
        if (cy > viewH * 0.7) {
            return "南侧";
        }
        if (cx < VIEW_W * 0.34) {
            return "西侧";
        }
        if (cx > VIEW_W * 0.7) {
            return "东侧";
        }
        return "中部";
    }

    private static double round(double value) {
        return Math.round(value * 10d) / 10d;
    }

    public static String pointsJson(List<double[]> pts) {
        StringBuilder builder = new StringBuilder("[");
        for (int i = 0; i < pts.size(); i += 1) {
            if (i > 0) {
                builder.append(',');
            }
            builder.append('[').append(fmt(pts.get(i)[0])).append(',').append(fmt(pts.get(i)[1])).append(']');
        }
        return builder.append(']').toString();
    }

    private static String fmt(double value) {
        return value == Math.rint(value) ? String.valueOf((long) value) : String.valueOf(value);
    }

    /* ------------------------------- 底图 SVG ------------------------------- */

    /**
     * 底图 SVG：地块与道路直接采用源系统的配色（灰底白厂房 + 浅绿路网），
     * 建筑名按源系统的样式逐块标成青蓝色小字（允许压出建筑外框，和源图一致）；
     * 路名不画在底图上——源图里也只有零星几条，密度太高会糊住厂房，
     * 前端选中路段时再单独标。
     */
    private static String buildSvg(List<Parcel> polygons, List<LineShape> lines, Projector projector, int viewW,
            int viewH) {
        StringBuilder svg = new StringBuilder(48000);
        svg.append("<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 ").append(viewW).append(' ')
                .append(viewH).append("\">");
        svg.append("<rect width=\"").append(viewW).append("\" height=\"").append(viewH)
                .append("\" fill=\"#EDEFF2\"/>");

        // 地块按 z_index 叠放，填充 / 边框 / 线宽都取自源系统
        List<Parcel> ordered = new ArrayList<>(polygons);
        ordered.sort(Comparator.comparingInt((Parcel p) -> p.zIndex));
        svg.append("<g stroke-linejoin=\"round\">");
        for (Parcel parcel : ordered) {
            svg.append("<path d=\"").append(pathOf(parcel.projected)).append("\" fill=\"").append(parcel.fill)
                    .append("\" stroke=\"").append(parcel.frame).append("\" stroke-width=\"")
                    .append(fmt(parcel.frameWidth)).append("\"/>");
        }
        svg.append("</g>");

        // 外围道路：黄金园路、黄金园路辅路、龙家湖大桥、武咸路在源系统里是底图瓦片画的，
        // 接口不返回，这里按固化的中心线重画（白边 + 路面），宽度按米换算
        svg.append("<g class=\"context-roads\" fill=\"none\" stroke-linecap=\"round\" stroke-linejoin=\"round\">");
        for (MapContextRoads.Road road : MapContextRoads.all()) {
            List<double[]> points = new ArrayList<>();
            for (double[] pt : road.points) {
                points.add(pt);
            }
            String line = polylineOf(points, projector);
            double width = road.widthM * projector.scale;
            svg.append("<polyline points=\"").append(line).append("\" stroke=\"").append(road.casing)
                    .append("\" stroke-width=\"").append(fmt(width + 1.6d)).append("\"/>");
            svg.append("<polyline points=\"").append(line).append("\" stroke=\"").append(road.fill)
                    .append("\" stroke-width=\"").append(fmt(width)).append("\"/>");
        }
        svg.append("</g>");

        // 路网：先描一层略深的边，再铺源系统线色，细线放大后也不会糊
        svg.append("<g fill=\"none\" stroke-linecap=\"round\" stroke-linejoin=\"round\">");
        for (LineShape line : lines) {
            double width = roadWidth(line.width);
            String points = polylineOf(line.pts, projector);
            svg.append("<polyline points=\"").append(points).append("\" stroke=\"")
                    .append(darken(line.color, 0.92d)).append("\" stroke-width=\"")
                    .append(fmt(width + 0.8d)).append("\"/>");
            svg.append("<polyline points=\"").append(points).append("\" stroke=\"").append(line.color)
                    .append("\" stroke-width=\"").append(fmt(width)).append("\"/>");
        }
        svg.append("</g>");

        // 建筑名：源系统把每个厂房的名称直接压在地块中间（青蓝色、无描边、可溢出外框），
        // 按面积从大到小依次放，和已放好的标签撞得太狠就跳过，避免密处堆字
        svg.append("<g class=\"labels\" font-family=\"-apple-system,BlinkMacSystemFont,'PingFang SC','Microsoft YaHei',sans-serif\"")
                .append(" fill=\"#3FA5C6\" text-anchor=\"middle\">");
        List<Parcel> named = new ArrayList<>();
        for (Parcel parcel : polygons) {
            if (!parcel.name.startsWith("区块")) {
                named.add(parcel);
            }
        }
        named.sort(Comparator.comparingDouble((Parcel p) -> boxArea(p.projected)).reversed());
        List<double[]> placed = new ArrayList<>();
        for (Parcel parcel : named) {
            double[] b = boxOf(parcel.projected);
            // 零星小面（几平米的机位、井盖之类）不标，否则满屏碎字
            if (b[2] < 10d || b[3] < 7d) {
                continue;
            }
            double cx = Math.min(Math.max(b[4], 10d), viewW - 10d);
            double cy = Math.min(Math.max(b[5], 8d), viewH - 6d);
            double textW = labelWidth(parcel.name, LABEL_SIZE);
            double textH = LABEL_SIZE * 1.15d;
            boolean crowded = false;
            for (double[] other : placed) {
                double dx = Math.abs(other[0] - cx) * 2 / (other[2] + textW);
                double dy = Math.abs(other[1] - cy) * 2 / (other[3] + textH);
                // 两个方向都重叠超过一半才算撞上，允许标签互相轻微擦边
                if (dx < 0.5d && dy < 0.5d) {
                    crowded = true;
                    break;
                }
            }
            if (crowded) {
                continue;
            }
            placed.add(new double[] {cx, cy, textW, textH});
            svg.append("<text x=\"").append(fmt(round(cx))).append("\" y=\"")
                    .append(fmt(round(cy + LABEL_SIZE / 3))).append("\" font-size=\"").append(fmt(LABEL_SIZE))
                    .append("\">").append(parcel.name).append("</text>");
        }
        svg.append("</g>");

        appendContextLabels(svg, projector, viewW, viewH);
        svg.append("</svg>");
        return svg.toString();
    }

    /**
     * 外围道路路名：沿道路走向旋转（南北向的路名就是竖排），取折线中部，
     * 越界的文字夹回画面内，避免贴边被裁成半截。
     */
    private static void appendContextLabels(StringBuilder svg, Projector projector, int viewW, int viewH) {
        StringBuilder group = new StringBuilder(512);
        for (MapContextRoads.Road road : MapContextRoads.all()) {
            if (!road.label || road.points.length < 2) {
                continue;
            }
            int mid = (int) Math.round(road.labelAt * (road.points.length - 1));
            double[] cur = road.points[mid];
            double[] prev = road.points[Math.max(0, mid - 1)];
            double[] next = road.points[Math.min(road.points.length - 1, mid + 1)];
            double[] curView = projector.view(cur[0], cur[1]);
            double[] prevView = projector.view(prev[0], prev[1]);
            double[] nextView = projector.view(next[0], next[1]);
            double x = curView[0];
            double y = curView[1];
            double dx = nextView[0] - prevView[0];
            double dy = nextView[1] - prevView[1];
            double angle = Math.toDegrees(Math.atan2(dy, dx));
            // 保持文字不倒着写：竖排时统一成从下往上读
            if (angle > 90d || angle < -90d) {
                angle += 180d;
            }
            x = Math.min(Math.max(x, 20d), viewW - 20d);
            y = Math.min(Math.max(y, 14d), viewH - 12d);
            group.append("<text x=\"").append(fmt(round(x))).append("\" y=\"").append(fmt(round(y)))
                    .append("\" font-size=\"7\" transform=\"rotate(").append(fmt(Math.round(angle * 10) / 10d))
                    .append(' ').append(fmt(round(x))).append(' ').append(fmt(round(y))).append(")\">")
                    .append(road.name).append("</text>");
        }
        if (group.length() == 0) {
            return;
        }
        svg.append("<g class=\"context-labels\" fill=\"#5D6B7A\" font-size=\"7\" font-weight=\"600\"")
                .append(" text-anchor=\"middle\" font-family=\"-apple-system,BlinkMacSystemFont,'PingFang SC',")
                .append("'Microsoft YaHei',sans-serif\" paint-order=\"stroke\" stroke=\"#FFFFFF\"")
                .append(" stroke-width=\"1.6\" stroke-linejoin=\"round\">").append(group).append("</g>");
    }

    /** 中文按 1 个字宽、ASCII 按 0.56 个字宽估标签宽度，用于避让判断。 */
    private static double labelWidth(String text, double size) {
        double units = 0;
        for (int i = 0; i < text.length(); i += 1) {
            units += text.charAt(i) < 128 ? 0.56d : 1d;
        }
        return units * size;
    }

    /** 源系统 line_width（编辑器像素）→ 视口线宽：主路 9 与支路 3 分两档。 */
    public static double roadWidth(int sourceWidth) {
        return sourceWidth >= 9 ? 3.2d : 1.6d;
    }

    /** 只接受 #RGB / #RRGGBB，其余（transparent、空）走兜底色。 */
    private static String hexOr(String value, String fallback) {
        if (value == null) {
            return fallback;
        }
        String text = value.trim();
        return text.matches("#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?") ? text.toUpperCase() : fallback;
    }

    /** 边框色：源系统给透明或与填充同色时，压深一档，否则白厂房在浅灰底上会糊在一起。 */
    private static String borderOf(String fill, String frame) {
        String value = hexOr(frame, "");
        if (value.isEmpty() || "#FFFFFF".equals(value) || value.equalsIgnoreCase(fill)) {
            return "none".equals(fill) ? "#DDE2E9" : darken(fill, 0.9d);
        }
        return value;
    }

    private static String darken(String hex, double factor) {
        String value = hexOr(hex, "#CCCCCC").substring(1);
        if (value.length() == 3) {
            value = "" + value.charAt(0) + value.charAt(0) + value.charAt(1) + value.charAt(1)
                    + value.charAt(2) + value.charAt(2);
        }
        StringBuilder out = new StringBuilder("#");
        for (int i = 0; i < 3; i += 1) {
            int part = Integer.parseInt(value.substring(i * 2, i * 2 + 2), 16);
            out.append(String.format("%02X", Math.max(0, Math.min(255, (int) Math.round(part * factor)))));
        }
        return out.toString();
    }

    private static String pathOf(List<double[]> projected) {
        StringBuilder builder = new StringBuilder();
        for (int i = 0; i < projected.size(); i += 1) {
            builder.append(i == 0 ? 'M' : 'L').append(fmt(projected.get(i)[0])).append(' ')
                    .append(fmt(projected.get(i)[1]));
            if (i < projected.size() - 1) {
                builder.append(' ');
            }
        }
        return builder.append(" Z").toString();
    }

    private static String polylineOf(List<double[]> pts, Projector projector) {
        StringBuilder builder = new StringBuilder();
        for (int i = 0; i < pts.size(); i += 1) {
            if (i > 0) {
                builder.append(' ');
            }
            double[] view = projector.view(pts.get(i)[0], pts.get(i)[1]);
            builder.append(fmt(round(view[0]))).append(',').append(fmt(round(view[1])));
        }
        return builder.toString();
    }

    private static double boxArea(List<double[]> pts) {
        double[] b = boxOf(pts);
        return b[2] * b[3];
    }

    /** 返回 [minX,minY,width,height,centerX,centerY]。 */
    private static double[] boxOf(List<double[]> pts) {
        double minX = Double.MAX_VALUE, minY = Double.MAX_VALUE, maxX = -Double.MAX_VALUE, maxY = -Double.MAX_VALUE;
        for (double[] pt : pts) {
            minX = Math.min(minX, pt[0]);
            minY = Math.min(minY, pt[1]);
            maxX = Math.max(maxX, pt[0]);
            maxY = Math.max(maxY, pt[1]);
        }
        return new double[] {minX, minY, maxX - minX, maxY - minY, minX + (maxX - minX) / 2,
                minY + (maxY - minY) / 2};
    }
}
