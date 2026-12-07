package com.pcxx.roadoccupy.service;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;

import com.fasterxml.jackson.databind.JsonNode;
import com.pcxx.roadoccupy.config.AppProperties;
import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.support.JsonCodec;
import com.pcxx.roadoccupy.vo.CredentialSecretVO;
import com.pcxx.roadoccupy.vo.MapSiteVO;

/**
 * 把源系统的 v6 地图转成本系统可以直接渲染的平面图。
 * <p>
 * 几何不落库：每次按缓存周期从源系统拉取 → 等距柱状投影到 400 宽的视口 →
 * 生成底图 SVG 与道路要素。源系统不可用时返回 {@code null}，
 * 由 {@link MapService} 回退到本地库里的设计稿底图。
 */
@Service
public class SourceMapService {

    private static final Logger log = LoggerFactory.getLogger(SourceMapService.class);

    /** 视口宽度固定 400，高度按厂区真实宽高比换算。 */
    private static final double VIEW_W = 400d;
    /** 1 度纬度约 110540 米；经度按 cos(纬度) 收缩。 */
    private static final double METERS_PER_LAT = 110540d;
    private static final double METERS_PER_LNG = 111320d;
    /** 路名点位与路线的关联距离上限（度），约 65 米。 */
    private static final double LABEL_MATCH_DEGREE = 0.0006d;

    private final AppProperties properties;
    private final CredentialService credentialService;
    private final SourceMapClient client;
    private final JsonCodec jsonCodec;

    private volatile Snapshot cache;
    private volatile long loadedAt;
    private volatile long failureUntil;

    public SourceMapService(AppProperties properties, CredentialService credentialService, SourceMapClient client,
            JsonCodec jsonCodec) {
        this.properties = properties;
        this.credentialService = credentialService;
        this.client = client;
        this.jsonCodec = jsonCodec;
    }

    /** 一次源地图快照：底图 + 道路要素，全部在内存里，不写库。 */
    public static class Snapshot {
        public final MapSiteVO site;
        public final List<Road> roads;

        Snapshot(MapSiteVO site, List<Road> roads) {
            this.site = site;
            this.roads = roads;
        }
    }

    /** 源地图快照；源系统不可用或无凭据时返回 null。 */
    public Snapshot snapshot() {
        AppProperties.Integration conf = properties.getIntegration();
        long now = System.currentTimeMillis();
        Snapshot value = cache;
        if (value != null && now - loadedAt < conf.getMapCacheSeconds() * 1000L) {
            return value;
        }
        if (now < failureUntil) {
            return null;
        }
        synchronized (this) {
            if (cache != null && System.currentTimeMillis() - loadedAt < conf.getMapCacheSeconds() * 1000L) {
                return cache;
            }
            try {
                Snapshot loaded = build();
                cache = loaded;
                loadedAt = System.currentTimeMillis();
                failureUntil = 0L;
                return loaded;
            } catch (RuntimeException ex) {
                failureUntil = System.currentTimeMillis() + conf.getMapFailureCooldownSeconds() * 1000L;
                log.warn("源系统地图不可用，回退本地底图：{}", ex.getMessage());
                return null;
            }
        }
    }

    private Snapshot build() {
        String systemCode = properties.getIntegration().getMapSystemCode();
        CredentialSecretVO credential = credentialService.resolve(systemCode, "system", "map-sync");
        SourceMapClient.RawMap raw = client.fetch(credential);

        // ---------------- 解析几何 ----------------
        List<Shape> polygons = new ArrayList<>();
        for (JsonNode node : raw.polygons) {
            List<double[]> pts = parse(node.path("pg_position").asText(""));
            if (pts.size() >= 3) {
                polygons.add(new Shape(node.path("polygon_name").asText(""), pts));
            }
        }
        List<LineShape> lines = new ArrayList<>();
        for (JsonNode node : raw.polylines) {
            List<double[]> pts = parse(node.path("line_position").asText(""));
            if (pts.size() >= 2) {
                lines.add(new LineShape(node.path("id").asLong(), node.path("line_width").asInt(3), pts));
            }
        }
        List<Label> labels = new ArrayList<>();
        for (JsonNode node : raw.points) {
            if (node.path("point_type").asInt(-1) != 0) {
                continue;
            }
            double lng = node.path("longitude").asDouble(Double.NaN);
            double lat = node.path("latitude").asDouble(Double.NaN);
            if (Double.isNaN(lng) || Double.isNaN(lat)) {
                continue;
            }
            labels.add(new Label(node.path("point_name").asText("").replaceAll("\\s+", ""), lng, lat));
        }

        // ---------------- 投影 ----------------
        double minX = Double.MAX_VALUE, maxX = -Double.MAX_VALUE;
        double minY = Double.MAX_VALUE, maxY = -Double.MAX_VALUE;
        for (Shape shape : polygons) {
            for (double[] pt : shape.pts) {
                minX = Math.min(minX, pt[0]); maxX = Math.max(maxX, pt[0]);
                minY = Math.min(minY, pt[1]); maxY = Math.max(maxY, pt[1]);
            }
        }
        for (LineShape line : lines) {
            for (double[] pt : line.pts) {
                minX = Math.min(minX, pt[0]); maxX = Math.max(maxX, pt[0]);
                minY = Math.min(minY, pt[1]); maxY = Math.max(maxY, pt[1]);
            }
        }
        if (minX >= maxX || minY >= maxY) {
            throw new IllegalStateException("源系统地图没有有效坐标");
        }
        double cosLat = Math.cos(Math.toRadians((minY + maxY) / 2));
        double scale = VIEW_W / ((maxX - minX) * cosLat);
        int viewH = (int) Math.round((maxY - minY) * scale);

        Projector projector = new Projector(minX, maxY, cosLat, scale);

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
        List<Road> roads = new ArrayList<>();
        int sort = 1;
        for (LineShape line : lines) {
            double length = lineLength(line.pts);
            if (length < 8) {
                continue;
            }
            List<double[]> projected = new ArrayList<>();
            for (double[] pt : line.pts) {
                projected.add(new double[] {round(projector.x(pt[0])), round(projector.y(pt[1]))});
            }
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
            roads.add(road);
        }

        // ---------------- 底图 SVG ----------------
        String svg = buildSvg(polygons, lines, projector, (int) VIEW_W, viewH);

        List<MapSiteVO.Feature> features = new ArrayList<>();
        for (Road road : roads) {
            features.add(MapSiteVO.Feature.builder()
                    .id(road.getFeatureId())
                    .type(road.getRoadType())
                    .name(road.getName())
                    .area(road.getArea())
                    .geometry(MapSiteVO.Geometry.builder()
                            .kind("polyline")
                            .points(jsonCodec.readRaw(road.getPointsJson()))
                            .lengthM(road.getLengthM().doubleValue())
                            .build())
                    .props(MapSiteVO.Props.builder()
                            .width(road.getWidthM() == null ? 0 : road.getWidthM().doubleValue())
                            .allowHalf(road.isAllowHalf())
                            .build())
                    .build());
        }

        MapSiteVO site = MapSiteVO.builder()
                .version("v6")
                .generator("v6-live")
                .projectName("武汉楚能二期项目")
                .updatedAt(LocalDateTime.now())
                .base(MapSiteVO.Base.builder()
                        .kind("svg")
                        .viewBox("0 0 " + (int) VIEW_W + " " + viewH)
                        .content(svg)
                        .build())
                .features(features)
                .build();
        log.info("源系统 v6 地图已转换：地块 {}、道路 {}、路名 {}、视口 400×{}", polygons.size(), roads.size(),
                lineNames.size(), viewH);
        return new Snapshot(site, roads);
    }

    /* ------------------------------- 几何计算 ------------------------------- */

    private static class Shape {
        final String name;
        final List<double[]> pts;

        Shape(String name, List<double[]> pts) {
            this.name = name;
            this.pts = pts;
        }
    }

    private static class LineShape {
        final long id;
        final int width;
        final List<double[]> pts;

        LineShape(long id, int width, List<double[]> pts) {
            this.id = id;
            this.width = width;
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
        final double minX;
        final double maxY;
        final double cosLat;
        final double scale;

        Projector(double minX, double maxY, double cosLat, double scale) {
            this.minX = minX;
            this.maxY = maxY;
            this.cosLat = cosLat;
            this.scale = scale;
        }

        double x(double lng) {
            return (lng - minX) * cosLat * scale;
        }

        double y(double lat) {
            return (maxY - lat) * scale;
        }
    }


    private static List<double[]> parse(String raw) {
        List<double[]> out = new ArrayList<>();
        if (raw == null || raw.trim().isEmpty()) {
            return out;
        }
        for (String pair : raw.split(";")) {
            String[] parts = pair.split(",");
            if (parts.length != 2) {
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

    private static String pointsJson(List<double[]> pts) {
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

    private String buildSvg(List<Shape> polygons, List<LineShape> lines, Projector projector, int viewW,
            int viewH) {
        StringBuilder svg = new StringBuilder(24000);
        svg.append("<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 ").append(viewW).append(' ')
                .append(viewH).append("\">");
        svg.append("<rect width=\"").append(viewW).append("\" height=\"").append(viewH)
                .append("\" fill=\"#fbfcfe\"/>");

        svg.append("<g fill=\"#e7edf6\" stroke=\"#bcc9db\" stroke-width=\"1.1\" stroke-linejoin=\"round\">");
        for (Shape shape : polygons) {
            svg.append("<path d=\"").append(pathOf(shape.pts, projector)).append("\"/>");
        }
        svg.append("</g>");

        svg.append("<g fill=\"none\" stroke-linecap=\"round\" stroke-linejoin=\"round\">");
        for (LineShape line : lines) {
            double width = line.width >= 9 ? 6.4 : 3.2;
            String points = polylineOf(line.pts, projector);
            svg.append("<polyline points=\"").append(points).append("\" stroke=\"#dfe7f2\" stroke-width=\"")
                    .append(fmt(width + 2)).append("\"/>");
            svg.append("<polyline points=\"").append(points).append("\" stroke=\"#c6d3e5\" stroke-width=\"")
                    .append(fmt(width)).append("\"/>");
        }
        svg.append("</g>");

        // 建筑名：只标进得去的地块，按宽高自适应，放不下就跳过
        svg.append("<g font-family=\"-apple-system,BlinkMacSystemFont,'PingFang SC','Microsoft YaHei',sans-serif\"")
                .append(" fill=\"#6b7d95\" text-anchor=\"middle\">");
        List<Shape> named = new ArrayList<>();
        for (Shape shape : polygons) {
            if (!shape.name.startsWith("区块")) {
                named.add(shape);
            }
        }
        named.sort(Comparator.comparingDouble((Shape s) -> boxArea(s.pts, projector)).reversed());
        List<double[]> placed = new ArrayList<>();
        for (Shape shape : named) {
            double[] b = boxOf(shape.pts, projector);
            int chars = shape.name.length();
            double size = Math.min(7.4, Math.max(4.4, Math.min((b[2] - 5) / Math.max(1, chars), b[3] / 2.5)));
            if (size < 4.5 || b[2] < 28 || b[3] < 15) {
                continue;
            }
            double cx = b[4], cy = b[5];
            boolean overlap = false;
            for (double[] other : placed) {
                if (Math.abs(other[4] - cx) < (other[2] + b[2]) / 2 && Math.abs(other[5] - cy) < (other[3] + b[3]) / 2) {
                    overlap = true;
                    break;
                }
            }
            if (overlap) {
                continue;
            }
            placed.add(b);
            svg.append("<text x=\"").append(fmt(round(cx))).append("\" y=\"")
                    .append(fmt(round(cy + size / 3))).append("\" font-size=\"")
                    .append(fmt(Math.round(size * 10) / 10d)).append("\">").append(shape.name).append("</text>");
        }
        svg.append("</g></svg>");
        return svg.toString();
    }

    private String pathOf(List<double[]> pts, Projector projector) {
        StringBuilder builder = new StringBuilder();
        for (int i = 0; i < pts.size(); i += 1) {
            builder.append(i == 0 ? 'M' : 'L').append(fmt(round(projector.x(pts.get(i)[0])))).append(' ')
                    .append(fmt(round(projector.y(pts.get(i)[1]))));
            if (i < pts.size() - 1) {
                builder.append(' ');
            }
        }
        return builder.append(" Z").toString();
    }

    private String polylineOf(List<double[]> pts, Projector projector) {
        StringBuilder builder = new StringBuilder();
        for (int i = 0; i < pts.size(); i += 1) {
            if (i > 0) {
                builder.append(' ');
            }
            builder.append(fmt(round(projector.x(pts.get(i)[0])))).append(',')
                    .append(fmt(round(projector.y(pts.get(i)[1]))));
        }
        return builder.toString();
    }

    private double boxArea(List<double[]> pts, Projector projector) {
        double[] b = boxOf(pts, projector);
        return b[2] * b[3];
    }

    /** 返回 [minX,minY,width,height,centerX,centerY]。 */
    private double[] boxOf(List<double[]> pts, Projector projector) {
        double minX = Double.MAX_VALUE, minY = Double.MAX_VALUE, maxX = -Double.MAX_VALUE, maxY = -Double.MAX_VALUE;
        for (double[] pt : pts) {
            double x = projector.x(pt[0]);
            double y = projector.y(pt[1]);
            minX = Math.min(minX, x);
            minY = Math.min(minY, y);
            maxX = Math.max(maxX, x);
            maxY = Math.max(maxY, y);
        }
        return new double[] {minX, minY, maxX - minX, maxY - minY, minX + (maxX - minX) / 2, minY + (maxY - minY) / 2};
    }
}
