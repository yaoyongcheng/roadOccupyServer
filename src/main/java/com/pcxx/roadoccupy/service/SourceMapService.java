package com.pcxx.roadoccupy.service;

import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;

import com.pcxx.roadoccupy.config.AppProperties;
import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.support.JsonCodec;
import com.pcxx.roadoccupy.vo.CredentialSecretVO;
import com.pcxx.roadoccupy.vo.MapSiteVO;

/**
 * 源系统 v6 地图的实时视图（带内存缓存）。
 * <p>
 * 只负责「拉取 + 投影 + 缓存」；投影算法在 {@link MapProjector}，与数据库快照同步共用。
 * 优先使用库里已有的快照（见 {@link MapSnapshotService}），这里作为快照缺失或过期时的兜底。
 */
@Service
public class SourceMapService {

    private static final Logger log = LoggerFactory.getLogger(SourceMapService.class);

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

        public Snapshot(MapSiteVO site, List<Road> roads) {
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

    /** 同步写库后让实时缓存失效，下一次读取直接用库里的新快照。 */
    public void invalidate() {
        synchronized (this) {
            cache = null;
            loadedAt = 0L;
            failureUntil = 0L;
        }
    }

    private Snapshot build() {
        String systemCode = properties.getIntegration().getMapSystemCode();
        CredentialSecretVO credential = credentialService.resolve(systemCode, "system", "map-live");
        SourceMapClient.RawMap raw = client.fetch(credential);
        MapProjector.Projection projection = MapProjector.project(raw, jsonCodec);

        MapSiteVO site = MapSiteVO.builder()
                .version("v6")
                .generator("v6-live")
                .projectName("武汉楚能二期项目")
                .updatedAt(LocalDateTime.now())
                .base(MapSiteVO.Base.builder()
                        .kind("svg")
                        .viewBox("0 0 " + projection.viewW + " " + projection.viewH)
                        .content(projection.svg)
                        .build())
                .features(MapProjector.features(projection.roads, jsonCodec))
                .labels(labelsOf(projection.labels))
                .build();
        log.info("源系统 v6 地图已转换：地块 {}、道路 {}、点位 {}、视口 400×{}", projection.polygonCount,
                projection.roads.size(), projection.pointCount, projection.viewH);
        return new Snapshot(site, projection.roads);
    }

    private static List<MapSiteVO.Label> labelsOf(List<MapProjector.MapLabel> source) {
        List<MapSiteVO.Label> labels = new ArrayList<>();
        for (MapProjector.MapLabel label : source) {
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
}
