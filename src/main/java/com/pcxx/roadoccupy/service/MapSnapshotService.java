package com.pcxx.roadoccupy.service;

import java.math.BigDecimal;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.List;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.pcxx.roadoccupy.config.AppProperties;
import com.pcxx.roadoccupy.domain.entity.MapSnapshot;
import com.pcxx.roadoccupy.domain.entity.MapSnapshotFeature;
import com.pcxx.roadoccupy.domain.entity.MapSnapshotPicture;
import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.repository.MapSnapshotFeatureRepository;
import com.pcxx.roadoccupy.repository.MapSnapshotPictureRepository;
import com.pcxx.roadoccupy.repository.MapSnapshotRepository;
import com.pcxx.roadoccupy.repository.RoadRepository;
import com.pcxx.roadoccupy.support.JsonCodec;
import com.pcxx.roadoccupy.vo.CredentialSecretVO;
import com.pcxx.roadoccupy.vo.MapSiteVO;
import com.pcxx.roadoccupy.vo.MapSnapshotVO;

/**
 * 源系统地图资源的「拉一次、存库、以后读库」。
 * <p>
 * 拉取顺序照着源系统自己的逻辑：登录 8081 拿令牌 →
 * 读版本元数据 {@code /api/map/map-versions/{id}} →
 * 读预览图元数据 {@code /api/map/map-version-pictures/version/{id}} 并下载 {@code image/{pictureId}} →
 * 读矢量 {@code polygons / polylines / points}。
 * 结果投影后用一次事务写进 {@code map_snapshot} / {@code map_snapshot_feature} /
 * {@code map_snapshot_picture}，运行时不再依赖外网。
 */
@Service
public class MapSnapshotService {

    private static final Logger log = LoggerFactory.getLogger(MapSnapshotService.class);

    private final AppProperties properties;
    private final CredentialService credentialService;
    private final SourceMapClient client;
    private final SourceMapService sourceMapService;
    private final MapSnapshotRepository snapshotRepository;
    private final MapSnapshotFeatureRepository featureRepository;
    private final MapSnapshotPictureRepository pictureRepository;
    private final RoadRepository roadRepository;
    private final JsonCodec jsonCodec;

    private volatile DbSnapshot cache;

    public MapSnapshotService(AppProperties properties, CredentialService credentialService, SourceMapClient client,
            SourceMapService sourceMapService, MapSnapshotRepository snapshotRepository,
            MapSnapshotFeatureRepository featureRepository, MapSnapshotPictureRepository pictureRepository,
            RoadRepository roadRepository, JsonCodec jsonCodec) {
        this.properties = properties;
        this.credentialService = credentialService;
        this.client = client;
        this.sourceMapService = sourceMapService;
        this.snapshotRepository = snapshotRepository;
        this.featureRepository = featureRepository;
        this.pictureRepository = pictureRepository;
        this.roadRepository = roadRepository;
        this.jsonCodec = jsonCodec;
    }

    /** 库里快照的只读视图。 */
    public static class DbSnapshot {
        public final MapSiteVO site;
        public final List<Road> roads;

        DbSnapshot(MapSiteVO site, List<Road> roads) {
            this.site = site;
            this.roads = roads;
        }
    }

    /** 当前快照；库里还没有同步过时返回 null。 */
    public DbSnapshot current() {
        DbSnapshot value = cache;
        if (value != null) {
            return value;
        }
        synchronized (this) {
            if (cache != null) {
                return cache;
            }
            MapSnapshot row = currentRow();
            if (row == null) {
                return null;
            }
            cache = load(row);
            return cache;
        }
    }

    public void invalidate() {
        synchronized (this) {
            cache = null;
        }
    }

    private MapSnapshot currentRow() {
        return snapshotRepository
                .findFirstBySystemCodeAndCurrentTrueOrderByIdDesc(properties.getIntegration().getMapSystemCode())
                .orElse(null);
    }

    private DbSnapshot load(MapSnapshot row) {
        List<Road> roads = new ArrayList<>();
        for (MapSnapshotFeature feature : featureRepository
                .findBySnapshotIdAndFeatureTypeOrderBySortNoAsc(row.getId(), "ROAD")) {
            Road road = new Road();
            road.setFeatureId(feature.getFeatureId());
            road.setName(feature.getName() == null ? feature.getFeatureId() : feature.getName());
            road.setArea(feature.getArea() == null ? "中部" : feature.getArea());
            road.setRoadType("ROAD");
            road.setPointsJson(feature.getGeometryJson());
            road.setSourceGeometry(feature.getSourceGeometry());
            road.setLengthM(feature.getLengthM() == null ? BigDecimal.ZERO : feature.getLengthM());
            road.setWidthM(feature.getWidthM() == null ? BigDecimal.ZERO : feature.getWidthM());
            road.setAllowHalf(Boolean.TRUE.equals(feature.getAllowHalf()));
            road.setSortNo(feature.getSortNo() == null ? 0 : feature.getSortNo());
            roads.add(road);
        }

        // 建筑名标签：库里存着每栋楼投影后的面坐标，读出来算「落在楼内的锚点」，
        // 不需要为了改标签样式重新从源系统同步一次。
        List<MapProjector.Parcel> parcels = new ArrayList<>();
        for (MapSnapshotFeature feature : featureRepository
                .findBySnapshotIdAndFeatureTypeOrderBySortNoAsc(row.getId(), "PARCEL")) {
            List<double[]> projected = toPoints(jsonCodec.readRaw(feature.getGeometryJson()));
            if (projected.size() < 3) {
                continue;
            }
            MapProjector.Parcel parcel = new MapProjector.Parcel();
            parcel.sourceId = feature.getSourceId() == null ? 0L : feature.getSourceId();
            parcel.name = feature.getName() == null ? "" : feature.getName();
            parcel.zIndex = feature.getZIndex() == null ? 0 : feature.getZIndex();
            parcel.projected = projected;
            parcels.add(parcel);
        }

        MapSiteVO site = MapSiteVO.builder()
                .version(row.getVersionName() == null ? "v6" : row.getVersionName())
                .generator("v6-db")
                .projectName("武汉楚能二期项目")
                .updatedAt(row.getFetchedAt())
                .base(MapSiteVO.Base.builder()
                        .kind("svg")
                        .viewBox("0 0 " + row.getViewW() + " " + row.getViewH())
                        .content(row.getBaseSvg())
                        .build())
                .features(MapProjector.features(roads, jsonCodec))
                .labels(labelsOf(parcels, row.getViewW(), row.getViewH()))
                .build();
        return new DbSnapshot(site, roads);
    }

    /** 库里的面坐标（[[x,y],...]）→ double[][]，兼容整数值被解析成 Integer 的情况。 */
    private static List<double[]> toPoints(Object raw) {
        List<double[]> out = new ArrayList<>();
        if (!(raw instanceof List)) {
            return out;
        }
        for (Object item : (List<?>) raw) {
            if (!(item instanceof List) || ((List<?>) item).size() < 2) {
                continue;
            }
            List<?> pair = (List<?>) item;
            if (pair.get(0) instanceof Number && pair.get(1) instanceof Number) {
                out.add(new double[] {((Number) pair.get(0)).doubleValue(), ((Number) pair.get(1)).doubleValue()});
            }
        }
        return out;
    }

    private static List<MapSiteVO.Label> labelsOf(List<MapProjector.Parcel> parcels, Integer viewW, Integer viewH) {
        List<MapSiteVO.Label> labels = new ArrayList<>();
        if (parcels.isEmpty() || viewW == null || viewH == null || viewW <= 0 || viewH <= 0) {
            return labels;
        }
        for (MapProjector.MapLabel label : MapProjector.buildingLabels(parcels, viewW, viewH)) {
            labels.add(MapSiteVO.Label.builder()
                    .name(label.name)
                    .x(label.x)
                    .y(label.y)
                    .w(label.w)
                    .h(label.h)
                    .build());
        }
        return labels;
    }

    /** 当前快照概要；没有快照返回 null。 */
    public MapSnapshotVO status() {
        MapSnapshot row = currentRow();
        if (row == null) {
            return null;
        }
        MapSnapshotPicture picture = pictureRepository.findFirstBySnapshotIdOrderByIdDesc(row.getId()).orElse(null);
        return MapSnapshotVO.builder()
                .id(row.getId())
                .systemCode(row.getSystemCode())
                .projectId(row.getProjectId())
                .versionId(row.getVersionId())
                .versionName(row.getVersionName())
                .versionDesc(row.getVersionDesc())
                .sourceUpdatedAt(row.getSourceUpdatedAt())
                .fetchedAt(row.getFetchedAt())
                .viewWidth(row.getViewW())
                .viewHeight(row.getViewH())
                .polygonCount(row.getPolygonCount())
                .lineCount(row.getLineCount())
                .pointCount(row.getPointCount())
                .roadCount(row.getRoadCount())
                .pictureName(picture == null ? null : picture.getPictureName())
                .pictureBytes(picture == null ? null : picture.getByteSize())
                .build();
    }

    /** 当前快照的预览截图；没有则 null。 */
    @Transactional(readOnly = true)
    public MapSnapshotPicture picture() {
        MapSnapshot row = currentRow();
        if (row == null) {
            return null;
        }
        return pictureRepository.findFirstBySnapshotIdOrderByIdDesc(row.getId()).orElse(null);
    }

    /** 历史快照列表（按 id 倒序，最多 10 条），便于回滚。 */
    @Transactional(readOnly = true)
    public List<MapSnapshotVO> history() {
        List<MapSnapshotVO> list = new ArrayList<>();
        for (MapSnapshot row : snapshotRepository
                .findTop10BySystemCodeOrderByIdDesc(properties.getIntegration().getMapSystemCode())) {
            list.add(MapSnapshotVO.builder()
                    .id(row.getId())
                    .systemCode(row.getSystemCode())
                    .projectId(row.getProjectId())
                    .versionId(row.getVersionId())
                    .versionName(row.getVersionName())
                    .versionDesc(row.getVersionDesc())
                    .sourceUpdatedAt(row.getSourceUpdatedAt())
                    .fetchedAt(row.getFetchedAt())
                    .viewWidth(row.getViewW())
                    .viewHeight(row.getViewH())
                    .polygonCount(row.getPolygonCount())
                    .lineCount(row.getLineCount())
                    .pointCount(row.getPointCount())
                    .roadCount(row.getRoadCount())
                    .build());
        }
        return list;
    }

    /**
     * 从源系统完整拉一次并写库。
     * 任何一步失败都抛异常，事务回滚，旧快照仍是当前版本。
     */
    @Transactional
    public MapSnapshotVO sync(String operator) {
        AppProperties.Integration conf = properties.getIntegration();
        String systemCode = conf.getMapSystemCode();
        long versionId = conf.getMapVersionId();

        CredentialSecretVO credential = credentialService.resolve(systemCode, operator, "map-sync");
        SourceMapClient.Session session = client.open(credential);
        SourceMapClient.VersionInfo version = client.version(session, versionId);
        SourceMapClient.PictureInfo pictureInfo = client.picture(session, versionId);
        SourceMapClient.RawMap raw = client.fetch(session);
        MapProjector.Projection projection = MapProjector.project(raw, jsonCodec);

        byte[] pictureBytes = null;
        String contentType = "image/png";
        if (pictureInfo != null) {
            try {
                pictureBytes = client.image(session, pictureInfo);
                contentType = sniffContentType(pictureBytes);
            } catch (RuntimeException ex) {
                // 预览图只是留档，下载失败不该让整次同步失败
                log.warn("预览图下载失败，仅同步矢量：{}", ex.getMessage());
                pictureBytes = null;
            }
        }

        MapSnapshot snapshot = new MapSnapshot();
        snapshot.setSystemCode(systemCode);
        snapshot.setProjectId(version == null || version.projectId.isEmpty() ? conf.getMapProjectId()
                : version.projectId);
        snapshot.setVersionId(versionId);
        snapshot.setVersionName(version == null || version.versionName.isEmpty() ? "v" + versionId
                : version.versionName);
        snapshot.setVersionDesc(version == null ? null : truncate(version.description, 255));
        snapshot.setSourceUpdatedAt(parseTime(version == null ? null : version.updatedAt));
        snapshot.setFetchedAt(LocalDateTime.now());
        snapshot.setViewW(projection.viewW);
        snapshot.setViewH(projection.viewH);
        snapshot.setBaseSvg(projection.svg);
        snapshot.setPolygonCount(projection.polygonCount);
        snapshot.setLineCount(projection.lineCount);
        snapshot.setPointCount(projection.pointCount);
        snapshot.setRoadCount(projection.roads.size());
        snapshot.setCurrent(true);
        snapshot.setCreatedAt(LocalDateTime.now());

        snapshotRepository.clearCurrent(systemCode);
        MapSnapshot saved = snapshotRepository.save(snapshot);

        List<MapSnapshotFeature> features = new ArrayList<>();
        int sort = 1;
        for (Road road : projection.roads) {
            MapSnapshotFeature feature = new MapSnapshotFeature();
            feature.setSnapshotId(saved.getId());
            feature.setFeatureId(road.getFeatureId());
            feature.setFeatureType("ROAD");
            feature.setSourceId(parseSourceId(road.getFeatureId()));
            feature.setName(road.getName());
            feature.setGeometryJson(road.getPointsJson());
            feature.setSourceGeometry(road.getSourceGeometry());
            feature.setLengthM(road.getLengthM());
            feature.setWidthM(road.getWidthM());
            feature.setAllowHalf(road.isAllowHalf());
            feature.setArea(road.getArea());
            feature.setSortNo(sort++);
            features.add(feature);
        }
        for (MapProjector.Parcel parcel : projection.parcels) {
            MapSnapshotFeature feature = new MapSnapshotFeature();
            feature.setSnapshotId(saved.getId());
            feature.setFeatureId("B" + parcel.sourceId);
            feature.setFeatureType("PARCEL");
            feature.setSourceId(parcel.sourceId);
            feature.setName(parcel.name);
            feature.setGeometryJson(MapProjector.pointsJson(parcel.projected));
            feature.setSourceGeometry(parcel.source);
            feature.setZIndex(parcel.zIndex);
            feature.setSortNo(sort++);
            features.add(feature);
        }
        for (MapProjector.SourcePoint point : projection.points) {
            MapSnapshotFeature feature = new MapSnapshotFeature();
            feature.setSnapshotId(saved.getId());
            feature.setFeatureId("P" + point.sourceId);
            feature.setFeatureType("POINT");
            feature.setSourceId(point.sourceId);
            feature.setName(point.name);
            feature.setGeometryJson("[" + fmt(point.px) + "," + fmt(point.py) + "]");
            feature.setSourceGeometry(fmt(point.lng) + "," + fmt(point.lat));
            feature.setZIndex(point.type);
            feature.setSortNo(sort++);
            features.add(feature);
        }
        featureRepository.saveAll(features);

        if (pictureBytes != null) {
            MapSnapshotPicture picture = new MapSnapshotPicture();
            picture.setSnapshotId(saved.getId());
            picture.setSourcePictureId(pictureInfo.pictureId);
            picture.setPictureName(truncate(pictureInfo.name, 255));
            picture.setContentType(contentType);
            picture.setByteSize(pictureBytes.length);
            picture.setContent(pictureBytes);
            picture.setFetchedAt(LocalDateTime.now());
            pictureRepository.save(picture);
        }

        invalidate();
        sourceMapService.invalidate();
        syncRoadTable(projection.roads);
        log.info("地图资源已入库：snapshot={} 版本={} 地块={} 路线={} 点位={} 截图={}B", saved.getId(),
                snapshot.getVersionName(), projection.polygonCount, projection.lineCount, projection.pointCount,
                pictureBytes == null ? 0 : pictureBytes.length);
        return status();
    }

    /**
     * 把源系统道路写进 road 表。
     * <p>
     * occupy_segment.feature_id 上有指向 road 的外键，源系统的 L 开头路 id 只有在 road 表存在，
     * 劳务端才提交得了占道单；这里按 id 覆盖写入，源系统改名 / 改线后同步一次就跟着变。
     */
    private void syncRoadTable(List<Road> roads) {
        for (Road road : roads) {
            Road row = roadRepository.findById(road.getFeatureId()).orElseGet(Road::new);
            row.setFeatureId(road.getFeatureId());
            row.setName(road.getName());
            row.setArea(road.getArea());
            row.setRoadType(road.getRoadType());
            row.setPointsJson(road.getPointsJson());
            row.setLengthM(road.getLengthM());
            row.setWidthM(road.getWidthM());
            row.setAllowHalf(road.isAllowHalf());
            row.setSortNo(road.getSortNo());
            roadRepository.save(row);
        }
        log.info("road 表已同步 {} 条源系统道路", roads.size());
    }

    private static String truncate(String value, int max) {
        if (value == null) {
            return null;
        }
        return value.length() <= max ? value : value.substring(0, max);
    }

    private static long parseSourceId(String featureId) {
        try {
            return Long.parseLong(featureId.substring(1));
        } catch (RuntimeException ex) {
            return 0L;
        }
    }

    private static LocalDateTime parseTime(String iso) {
        if (iso == null || iso.isEmpty()) {
            return null;
        }
        try {
            return OffsetDateTime.parse(iso).toLocalDateTime();
        } catch (DateTimeParseException ex) {
            try {
                return LocalDateTime.parse(iso);
            } catch (DateTimeParseException ignored) {
                return null;
            }
        }
    }

    /** 按文件头判断图片类型，源系统只返回 PNG/JPEG。 */
    private static String sniffContentType(byte[] bytes) {
        if (bytes != null && bytes.length > 3 && (bytes[0] & 0xFF) == 0xFF && (bytes[1] & 0xFF) == 0xD8) {
            return "image/jpeg";
        }
        return "image/png";
    }

    private static String fmt(double value) {
        return value == Math.rint(value) ? String.valueOf((long) value) : String.valueOf(value);
    }
}
